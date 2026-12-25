package repository

import (
	"fmt"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

// SearchDocuments reads current card fields, so edits and organization renames
// become searchable in the same transaction without a second index to synchronize.
const documentSearchPreviewRunes = 256

// The SQL projection fetches one extra character to signal truncation.
func searchPreview(text string) string {
	characters := []rune(text)
	if len(characters) > documentSearchPreviewRunes {
		return string(characters[:documentSearchPreviewRunes]) + "…"
	}
	return text
}

func (r *DocumentRepository) SearchDocuments(request dto.DocumentSearchRequest, scopes map[models.DocumentKind]models.DocumentAccessScope) (*dto.DocumentSearchResult, error) {
	result := &dto.DocumentSearchResult{Items: []dto.DocumentSearchItem{}, Page: request.Page, PageSize: request.PageSize}
	query, args := documentSearchQuery(request, scopes)
	if query == "" {
		return result, nil
	}
	// Even a small visible set can cross the JIT cost threshold. Scope the
	// setting to this search so pooled connections keep their session defaults.
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin document search: %w", err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SET LOCAL jit = off"); err != nil {
		return nil, fmt.Errorf("configure document search: %w", err)
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("search documents: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item dto.DocumentSearchItem
		if err := rows.Scan(&result.TotalCount, &item.ID, &item.KindCode, &item.RegistrationNumber,
			&item.RegistrationDate, &item.Content, &item.Resolution, &item.Correspondent, &item.Person); err != nil {
			return nil, err
		}
		if item.ID != "" {
			item.Content = searchPreview(item.Content)
			item.Resolution = searchPreview(item.Resolution)
			item.Correspondent = searchPreview(item.Correspondent)
			item.Person = searchPreview(item.Person)
			result.Items = append(result.Items, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("finish document search: %w", err)
	}
	return result, nil
}

func documentSearchQuery(request dto.DocumentSearchRequest, scopes map[models.DocumentKind]models.DocumentAccessScope) (string, []any) {
	args := []interface{}{request.Query}
	visibility, allowed := documentVisibilityScopes(scopes, &args)
	if allowed == "" {
		return "", nil
	}
	limit, offset := len(args)+1, len(args)+2
	preview := fmt.Sprintf("$%d", len(args)+3)
	args = append(args, request.PageSize, (request.Page-1)*request.PageSize, documentSearchPreviewRunes+1)
	// plainto_tsquery requires all meaningful words, regardless of which card
	// field contains them. Simple configuration also permits stop-word-only queries.
	query := visibility + `, query_config AS (
        SELECT CASE WHEN numnode(plainto_tsquery('russian', replace(lower($1), 'ё', 'е'))) = 0
            THEN 'simple'::regconfig ELSE 'russian'::regconfig END AS config
    ), search_query AS (
        SELECT config, plainto_tsquery(config, replace(lower($1), 'ё', 'е')) AS terms FROM query_config
    ), allowed_docs AS MATERIALIZED (
        SELECT d.id, d.kind, d.registration_number, d.registration_date, d.created_at, d.content
        FROM documents d WHERE ` + allowed + `
    ), fields AS (
        SELECT d.id, d.kind, d.registration_number, d.registration_date, d.created_at,
            CASE WHEN d.kind = 'administrative_order' THEN coalesce(ord.title, '') ELSE d.content END AS content,
            coalesce(res.text, '') AS resolution,
            CASE WHEN d.kind = 'outgoing_letter' THEN coalesce(org.name, '') ELSE coalesce(corr.names, '') END AS correspondent,
            CASE d.kind
                WHEN 'incoming_letter' THEN coalesce(inc.sender_signatory, '')
                WHEN 'outgoing_letter' THEN concat_ws('; ', nullif(out.sender_signatory, ''), nullif(out.addressee, ''))
                ELSE '' END AS person
        FROM allowed_docs d
        LEFT JOIN incoming_document_details inc ON inc.document_id = d.id
        LEFT JOIN outgoing_document_details out ON out.document_id = d.id
        LEFT JOIN organizations org ON org.id = out.recipient_org_id
        LEFT JOIN administrative_order_details ord ON ord.document_id = d.id
        LEFT JOIN (
            SELECT dr.document_id, string_agg(dr.resolution, '; ' ORDER BY dr.position, dr.id) AS text
            FROM document_resolutions dr
            WHERE dr.document_id IN (SELECT id FROM allowed_docs)
            GROUP BY dr.document_id
        ) res ON res.document_id = d.id
        LEFT JOIN (
            SELECT cr.document_id, string_agg(o.name, '; ' ORDER BY cr.position, cr.id) AS names
            FROM document_correspondent_registrations cr
            JOIN organizations o ON o.id = cr.correspondent_org_id
            WHERE cr.document_id IN (SELECT id FROM allowed_docs)
            GROUP BY cr.document_id
        ) corr ON corr.document_id = d.id
    ), vectors AS (
        SELECT f.*, q.terms,
            setweight(to_tsvector(q.config, replace(lower(content), 'ё', 'е')), 'A') ||
            setweight(to_tsvector(q.config, replace(lower(resolution), 'ё', 'е')), 'B') ||
            setweight(to_tsvector(q.config, replace(lower(correspondent), 'ё', 'е')), 'C') ||
            setweight(to_tsvector(q.config, replace(lower(person), 'ё', 'е')), 'C') AS vector
        FROM fields f CROSS JOIN search_query q
        -- Keep the vector projection separate so matching and ranking share it.
        OFFSET 0
    ), matched AS MATERIALIZED (
        SELECT id, kind, registration_number, registration_date, created_at,
            content, resolution, correspondent, person,
            ts_rank('{0.1,0.3,0.6,1.0}'::real[], vector, terms, 32) AS relevance
        FROM vectors WHERE vector @@ terms
    ), page AS (
        SELECT * FROM matched ORDER BY relevance DESC, created_at DESC, id DESC
        LIMIT $` + fmt.Sprint(limit) + ` OFFSET $` + fmt.Sprint(offset) + `
    )
    SELECT totals.count, coalesce(p.id::text, ''), coalesce(p.kind, ''),
        coalesce(p.registration_number, ''), coalesce(p.registration_date, DATE '1970-01-01'),
        LEFT(coalesce(p.content, ''), ` + preview + `), LEFT(coalesce(p.resolution, ''), ` + preview + `),
        LEFT(coalesce(p.correspondent, ''), ` + preview + `), LEFT(coalesce(p.person, ''), ` + preview + `)
    FROM (SELECT count(*) FROM matched) totals LEFT JOIN page p ON true
    ORDER BY p.relevance DESC, p.created_at DESC, p.id DESC`
	return query, args
}
