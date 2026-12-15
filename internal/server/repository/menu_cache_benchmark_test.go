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

// Run with -bench '^BenchmarkMenuCache$' -benchtime=1x on a disposable integration DB.
// Each iteration includes fixture creation. Compare the individual metrics only.
func BenchmarkMenuCache(b *testing.B) {
	for i := 0; i < b.N; i++ {
		for _, n := range []int{10000, 100000, 1000000} {
			db, user, empty := seedMenuBenchmark(b, n)
			repo := NewDocumentAccessRepository(database.Wrap(db))
			run := func(q string, args ...any) { execSQL(b, db, q, args...) }
			run(`create table menu_cache(user_id uuid primary key, kinds text[] not null)`)
			// Cache only kinds visible via documents. Direct actions remain live at login.
			refresh := visibleDocumentClosure("$1") + `
 insert into menu_cache(user_id,kinds)
 select $1,array(select distinct d.kind from visible v join documents d on d.id=v.id order by d.kind)
 on conflict(user_id) do update set kinds=excluded.kinds`
			read := func(id, want string) {
				var got string
				require.NoError(b, db.QueryRow("select kinds::text from menu_cache where user_id=$1", id).Scan(&got))
				require.Equal(b, want, got)
			}
			samples := map[string][]float64{}
			measure := func(name string, f func()) {
				start := time.Now()
				f()
				samples[name] = append(samples[name], float64(time.Since(start))/float64(time.Millisecond))
			}
			const base = "{incoming_letter,outgoing_letter}"
			run(refresh, user)
			read(user, base)
			run(refresh, empty)
			read(empty, "{}")
			for j := 0; j < 31; j++ {
				measure("actions", func() { _, err := repo.GetAllowedActions("", user); require.NoError(b, err) })
				measure("login", func() { _, err := repo.GetAllowedActions("", user); require.NoError(b, err); read(user, base) })
			}
			// A bridge from incoming to appeal grants access two edges from outgoing.
			for j := 0; j < 4; j++ {
				run(`insert into document_links(source_document_id,target_document_id,link_type,created_by)
 values(md5('1')::uuid,md5('2')::uuid,'related',$1)`, user)
				measure("add", func() { run(refresh, user) })
				read(user, "{citizen_appeal,incoming_letter,outgoing_letter}")
				measure("empty", func() { run(refresh, empty) })
				read(empty, "{}")
				run(`delete from document_links where source_document_id=md5('1')::uuid and target_document_id=md5('2')::uuid`)
				measure("remove", func() { run(refresh, user) })
				read(user, base)
			}
			for name, all := range samples {
				times := all[1:]
				sort.Float64s(times)
				median := (times[(len(times)-1)/2] + times[len(times)/2]) / 2
				b.ReportMetric(median, fmt.Sprintf("ms/%s-%d", name, n))
				b.Logf("%d %s median %.3f ms range %.3f..%.3f", n, name, median, times[0], times[len(times)-1])
			}
			require.NoError(b, db.Close())
		}
	}
}

func seedMenuBenchmark(b *testing.B, n int) (db *sql.DB, user, empty string) {
	db = integrationdb.Open(b)
	db.SetMaxOpenConns(1)

	user = insertIntegrationUser(b, db, "registrar").String()
	empty = insertIntegrationUser(b, db, "empty").String()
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
	return db, user, empty
}

// For a single edge change, traverse both endpoints without the edge. If only
// one side has direct access, the other side is exactly the visibility delta.
// Adjacent events must be processed in order against their own graph snapshot.
// This benchmark uses one related edge per pair and a registrar with no department.
const menuDelta = `
with recursive part(root,id) as (
 select id,id from (values ($2::uuid),($3::uuid)) t(id)
 union
 select p.root, case when l.source_document_id=p.id then l.target_document_id else l.source_document_id end
 from part p join document_links l on l.source_document_id=p.id or l.target_document_id=p.id
 where l.id<>$4
), members as (
 select p.root,d.kind,d.id,d.nomenclature_id from part p join documents d on d.id=p.id
), accessible as (
 select distinct m.root from members m join users u on u.id=$1 and u.is_active
 where exists(select from document_permissions a where a.kind_code=m.kind and a.is_allowed
 and a.action in ('register','control_deadlines') and
 ((a.subject_type='user' and a.subject_key=u.id::text) or
 (a.subject_type='department' and a.subject_key=u.department_id::text)))
 or exists(select from department_nomenclature n where n.department_id=u.department_id and n.nomenclature_id=m.nomenclature_id)
 or exists(select from deadline_executors e join document_deadline_controls c
 on e.id=c.executor_id or e.id=any(c.co_executor_ids)
 where e.user_id=u.id and c.document_id=m.id and c.status in ('active','completed'))
)
insert into menu_counts as mc(user_id,kind,total)
select $1,kind,count(*)*$5::bigint from members
where (select count(*) from accessible)=1 and root not in (select root from accessible)
group by kind
on conflict(user_id,kind) do update set total=mc.total+excluded.total`

func BenchmarkMenuDelta(b *testing.B) {
	for i := 0; i < b.N; i++ {
		for _, n := range []int{10000, 100000, 1000000} {
			db, user, empty := seedMenuBenchmark(b, n)
			run := func(q string, args ...any) { execSQL(b, db, q, args...) }
			run(`create table menu_counts(user_id uuid,kind text,total bigint not null,primary key(user_id,kind))`)
			start := time.Now()
			run(visibleDocumentClosure("$1")+`insert into menu_counts select $1,d.kind,count(*) from visible v join documents d on d.id=v.id group by d.kind`, user)
			b.Logf("%d initial registrar %v", n, time.Since(start))
			check := func(id string, appeals int) {
				var got string
				require.NoError(b, db.QueryRow(`select coalesce(string_agg(kind||'='||total,',' order by kind),'') from menu_counts where user_id=$1 and total<>0`, id).Scan(&got))
				want := ""
				if id == user {
					want = fmt.Sprintf("incoming_letter=%d,outgoing_letter=%d", n/4, n/4)
					if appeals > 0 {
						want = fmt.Sprintf("citizen_appeal=%d,", appeals) + want
					}
				}
				require.Equal(b, want, got)
			}
			check(user, 0)
			var src, dst, edge, other, alt string
			require.NoError(b, db.QueryRow("select md5('1')::uuid,md5('2')::uuid,gen_random_uuid(),md5('0')::uuid,gen_random_uuid()").Scan(&src, &dst, &edge, &other, &alt))
			change := func(add bool) {
				if add {
					run(`insert into document_links(id,source_document_id,target_document_id,link_type,created_by) values($1,$2,$3,'related',$4)`, edge, src, dst, user)
				} else {
					run("delete from document_links where id=$1", edge)
				}
			}
			for _, size := range []int{1, 100} {
				if size > 1 {
					run(`insert into document_links(source_document_id,target_document_id,link_type,created_by)
 select md5(i::text)::uuid,md5((i+4)::text)::uuid,'related',$1 from generate_series(2,2+4*($2::int-2),4)i`, user, size)
				}
				samples := map[string][]float64{}
				update := func(label, id string, sign int) {
					t := time.Now()
					run(menuDelta, id, src, dst, edge, sign)
					samples[label] = append(samples[label], time.Since(t).Seconds()*1000)
				}
				for j := 0; j < 21; j++ {
					change(true)
					update("add", user, 1)
					check(user, size)
					update("empty", empty, 1)
					check(empty, 0)
					change(false)
					update("remove", user, -1)
					check(user, 0)
				}
				// An alternate bridge keeps all appeals accessible after deletion.
				change(true)
				update("addCheck", user, 1)
				run(`insert into document_links(id,source_document_id,target_document_id,link_type,created_by)
 values($1,$2,$3,'related',$4)`, alt, other, dst, user)
				run(menuDelta, user, other, dst, alt, 1)
				check(user, size)
				change(false)
				update("keep", user, -1)
				check(user, size)
				run("delete from document_links where source_document_id=md5('0')::uuid and target_document_id=$1", dst)
				run(menuDelta, user, other, dst, alt, -1)
				check(user, 0)
				for _, label := range []string{"add", "remove", "empty"} {
					times := samples[label][1:]
					sort.Float64s(times)
					b.Logf("%d size=%d %s median %.3f ms p95 %.3f", n, size, label, (times[9]+times[10])/2, times[18])
				}
			}
			require.NoError(b, db.Close())
		}
	}
}

// BenchmarkSectionWorker exercises the actual transaction, including reader
// discovery and writes, separately from the one-reader SQL prototypes above.
// Use -benchtime=1x. The fixture has one registrar and one user without access.
func BenchmarkSectionWorker(b *testing.B) {
	for _, n := range []int{10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			db, user, _ := seedMenuBenchmark(b, n)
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
