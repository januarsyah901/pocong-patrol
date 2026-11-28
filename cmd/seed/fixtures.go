package main

const fixtures = `
WITH sites(n,label,lng,lat,category,summary) AS (
 VALUES
 (1,'Jl. Kaliurang km 5, Karangwuni',110.3811,-7.7639,'lampu_jalan','Lampu dekat penyeberangan padam'),
 (2,'Jl. Kaliurang km 5, Kocoran',110.3819,-7.7614,'jalan_rusak','Lubang di lajur menuju kampus'),
 (3,'Jl. Kaliurang km 6, Kentungan',110.3851,-7.7535,'drainase','Mulut selokan tertutup endapan'),
 (4,'Simpang Kentungan',110.3859,-7.7512,'infrastruktur_lain','Rambu penyeberangan miring'),
 (5,'Jl. Kaliurang km 6,5, Manggung',110.3879,-7.7472,'lampu_jalan','Lampu halte berkedip'),
 (6,'Jl. Kaliurang km 7, Banteng',110.3895,-7.7417,'jalan_rusak','Retak memanjang di tepi aspal'),
 (7,'Jl. Kaliurang km 7,5, Tambakan',110.3908,-7.7365,'drainase','Air menggenang dekat tikungan'),
 (8,'Jl. Kaliurang km 8, Dayu',110.3931,-7.7312,'infrastruktur_lain','Tutup bak kontrol bergeser'),
 (9,'Jl. Kaliurang km 8,5, Gentan',110.3950,-7.7268,'lampu_jalan','Dua lampu padam dekat gang'),
 (10,'Jl. Kaliurang km 9, Rejosari',110.3966,-7.7223,'jalan_rusak','Aspal bergelombang dekat simpang'),
 (11,'Jl. Kaliurang km 9,5, Ngaglik',110.3972,-7.7178,'drainase','Saluran meluap setelah hujan'),
 (12,'Jl. Kaliurang km 10, Sardonoharjo',110.3983,-7.7121,'infrastruktur_lain','Baut pagar pembatas lepas'),
 (13,'Jl. Kaliurang km 10,5, Candi',110.3997,-7.7076,'lampu_jalan','Lampu dekat zebra cross redup'),
 (14,'Jl. Kaliurang km 11, Candi',110.4003,-7.7033,'jalan_rusak','Lubang di depan mulut gang'),
 (15,'Jl. Kaliurang km 11,5, Besi',110.4019,-7.6987,'drainase','Kisi saluran tersumbat daun'),
 (16,'Jl. Kaliurang km 12, Besi',110.4031,-7.6945,'infrastruktur_lain','Marka penyeberangan memudar'),
 (17,'Jl. Kaliurang km 12,5, Sukoharjo',110.4042,-7.6899,'lampu_jalan','Lampu di sisi timur padam'),
 (18,'Jl. Kaliurang km 13, Ngemplak',110.4055,-7.6858,'jalan_rusak','Aspal terkelupas dekat belokan'),
 (19,'Jl. Kaliurang km 13,5, Umbulmartani',110.4071,-7.6813,'drainase','Selokan penuh pasir'),
 (20,'Jl. Kaliurang km 14, Umbulmartani',110.4092,-7.6771,'infrastruktur_lain','Trotoar ambles dekat akses gang'),
 (21,'Jl. Kaliurang km 14,5, Pakembinangun',110.4125,-7.6729,'lampu_jalan','Lampu depan halte mati total'),
 (22,'Jl. Kaliurang km 15, Pakem',110.4153,-7.6695,'jalan_rusak','Lubang kecil di bahu jalan'),
 (23,'Simpang Pasar Pakem',110.4180,-7.6668,'drainase','Genangan menutup bahu jalan'),
 (24,'Jl. Kaliurang km 16, Pakem',110.4210,-7.6627,'infrastruktur_lain','Pelat penutup gorong-gorong longgar')
), prepared AS (
 SELECT *, 'PP-KR' || substr('23456789', (n-1)/8+1, 1) || substr('23456789', (n-1)%8+1, 1) AS code,
 (ARRAY['baru','terverifikasi','diproses','selesai','ditolak','dibuka_kembali'])[(n-1)%6+1] AS status
 FROM sites
), added AS (
 INSERT INTO issues (ticket_code,category,severity,status,centroid,centroid_source,report_count,summary,
 location_label,needs_review,created_at,resolved_at)
 SELECT code,category,(ARRAY['rendah','tinggi','sedang'])[(n-1)%3+1],status,
 ST_SetSRID(ST_MakePoint(lng,lat),4326)::geography,'pin',CASE WHEN status IN ('baru','ditolak') THEN 1 ELSE 2+n%3 END,
 summary,label,status='baru',now()-n*interval '8 hours',CASE WHEN status='selesai' THEN now()-interval '12 hours' END
 FROM prepared ON CONFLICT (ticket_code) DO NOTHING
 RETURNING *
), residents AS (
 INSERT INTO reporters (phone_hash) SELECT encode(sha256(convert_to('demo-fixture-'||g,'UTF8')),'hex')
 FROM generate_series(1,4) AS g
 ON CONFLICT (phone_hash) DO UPDATE SET phone_hash=excluded.phone_hash
 RETURNING id, phone_hash
), demo_reports AS (
 INSERT INTO reports (issue_id,reporter_id,wamid,raw_text,geom,geo_source,confidence,needs_review,created_at)
 SELECT a.id,r.id,'seed-'||a.ticket_code||'-'||g,a.summary,a.centroid,'pin',1,a.needs_review,a.created_at
 FROM added a CROSS JOIN LATERAL generate_series(1,a.report_count) AS g
 JOIN residents r ON r.phone_hash=encode(sha256(convert_to('demo-fixture-'||g,'UTF8')),'hex')
)
INSERT INTO status_events (issue_id,to_status,actor,note,created_at)
SELECT id,status,'system:seed','Data demonstrasi sintetis',created_at FROM added;
`
