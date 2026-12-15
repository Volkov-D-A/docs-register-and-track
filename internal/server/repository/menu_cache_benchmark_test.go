package repository

import (
	"database/sql"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/stretchr/testify/require"
)

func seedMenuBenchmark(b *testing.B, n int) (db *sql.DB, user string) {
	db = integrationdb.Open(b)
	db.SetMaxOpenConns(1)

	user = insertIntegrationUser(b, db, "registrar").String()
	insertIntegrationUser(b, db, "empty")
	run := func(q string, args ...any) { execSQL(b, db, q, args...) }

	run(`insert into document_permissions(kind_code,subject_type,subject_key,action) values('outgoing_letter','user',$1,'register')`, user)
	run(`insert into nomenclature(id,name,index,year,kind_code,separator,numbering_mode)
 select md5(k)::uuid,k,'P'||i,2026,k,'/','index_and_number'
 from unnest(array['outgoing_letter','incoming_letter','citizen_appeal','administrative_order']) with ordinality t(k,i)`)
	run(`insert into documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,pages_count,created_by)
 select md5(i::text)::uuid,k,md5(k)::uuid,i::text,current_date,typ,'Test',1,$2
 from generate_series(0,$1::int-1)i cross join lateral (
 select (array['outgoing_letter','incoming_letter','citizen_appeal','administrative_order'])[1+i%4] k,
 (array['Письмо','Письмо','Обращение','Приказ'])[1+i%4] typ)t`, n, user)
	run(`insert into document_links(source_document_id,target_document_id,link_type,created_by)
 select md5(i::text)::uuid,md5((i+1)::text)::uuid,'related',$2 from generate_series(0,$1::int-1,4)i`, n, user)
	run("analyze")
	return db, user
}

// BenchmarkSectionWorker exercises the actual transaction, including reader
// discovery and writes.
// Use -benchtime=1x. The fixture has one registrar and one user without access.
func BenchmarkSectionWorker(b *testing.B) {
	for _, n := range []int{10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			db, user := seedMenuBenchmark(b, n)
			worker := SectionWorker{DB: db}
			repo := NewDocumentAccessRepository(database.Wrap(db))
			// Full initial builds include all seeded edges. Remove redundant fixture-only
			// work so that the timed invalidation is the only one in the document queue.
			execSQL(b, db, "delete from section_queue where document_id is not null")
			for {
				more, err := worker.Step(b.Context())
				require.NoError(b, err)
				if !more {
					break
				}
			}
			samples := map[string][]float64{}
			measure := func(name string, fn func()) {
				start := time.Now()
				fn()
				samples[name] = append(samples[name], float64(time.Since(start))/float64(time.Millisecond))
			}
			b.ResetTimer()
			for i := 0; i < 1+10*b.N; i++ {
				for _, op := range []string{"add", "remove"} {
					want := 0
					if op == "add" {
						want = 1
						execSQL(b, db, `insert into document_links(source_document_id,target_document_id,link_type,created_by) values(md5('1')::uuid,md5('2')::uuid,'related',$1)`, user)
					} else {
						execSQL(b, db, "delete from document_links where source_document_id=md5('1')::uuid")
					}
					measure(op, func() { more, err := worker.Step(b.Context()); require.NoError(b, err); require.True(b, more) })
					measure("read", func() {
						_, err := repo.GetAllowedActions("", user)
						require.NoError(b, err)
						counts, pending, err := repo.SectionCounts(user)
						require.NoError(b, err)
						require.False(b, pending)
						require.Equal(b, want, counts["citizen_appeal"])
					})
				}
			}
			for k, values := range samples {
				v := values[1:]
				sort.Float64s(v)
				b.ReportMetric((v[(len(v)-1)/2]+v[len(v)/2])/2, "ms/"+k)
			}
		})
	}
}
