package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"
)

func (s *simulator) play(full, paced bool) error {
	start := time.Now()
	at := func(seconds int) {
		if paced {
			time.Sleep(time.Until(start.Add(time.Duration(seconds) * time.Second)))
		}
	}
	lat, lng, err := s.findDemoSites()
	if err != nil {
		return err
	}
	fmt.Printf("1. Peta laporan warga: %s/\n", s.base)
	at(30)
	firstReport := "lampu jalan depan gang 3 mati, gelap banget"
	fmt.Printf("2. Warga A: %s → pin\n", firstReport)
	if err := s.report(s.prefix+"-a", firstReport, lat, lng); err != nil {
		return err
	}
	first, err := s.awaitIssue(lat, lng, "lampu_jalan", "baru", 1)
	if err != nil {
		return err
	}
	fmt.Printf("   Tiket %s terbit (+%.1fs dari awal)\n", first.Ticket, time.Since(start).Seconds())
	at(70)
	if err := s.request(http.MethodGet, "/api/issues/"+first.ID, nil, false, nil); err != nil {
		return err
	}
	fmt.Printf("3. Marker %s tersedia di peta\n", first.Ticket)
	at(90)
	if err := s.report(s.prefix+"-b", firstReport, lat, lng); err != nil {
		return err
	}
	merged, err := s.awaitIssue(lat, lng, "lampu_jalan", "terverifikasi", 2)
	if err != nil {
		return err
	}
	if merged.ID != first.ID {
		return errors.New("second report created a different issue")
	}
	fmt.Printf("4. %s terverifikasi, report_count=2\n", merged.Ticket)
	if !full {
		return nil
	}
	at(120)
	path := "/api/admin/issues/" + first.ID
	if err := s.request(http.MethodPost, "/api/admin/login", object{"username": os.Getenv("SEED_ADMIN_USER"), "password": os.Getenv("SEED_ADMIN_PASS")}, false, nil); err != nil {
		return err
	}
	if err := s.request(http.MethodPatch, path+"/status", object{"status": "diproses", "note": "Tim ronda menerima laporan"}, false, nil); err != nil {
		return err
	}
	if _, err := s.awaitIssue(lat, lng, "lampu_jalan", "diproses", 2); err != nil {
		return err
	}
	fmt.Printf("5. Admin memindahkan %s ke diproses\n", first.Ticket)
	at(150)
	fmt.Println("6. Laporan kedua dalam mode keyword fallback")
	if err := s.report(s.prefix+"-c", "ada lubang gede di jalan, bahaya", lat+0.001, lng); err != nil {
		return err
	}
	fallback, err := s.awaitIssue(lat+0.001, lng, "jalan_rusak", "baru", 1)
	if err != nil {
		return err
	}
	var detail issue
	if err := s.request(http.MethodGet, "/api/admin/issues/"+fallback.ID, nil, false, &detail); err != nil {
		return err
	}
	if !detail.NeedsReview {
		return errors.New("fallback ticket missing needs_review; set LLM_DISABLED=true on the server")
	}
	fmt.Printf("   Tiket %s perlu ditinjau (+%.1fs dari awal)\n", fallback.Ticket, time.Since(start).Seconds())
	at(170)
	var heatmap struct{ Points []object }
	if err := s.request(http.MethodGet, "/api/heatmap", nil, false, &heatmap); err != nil {
		return err
	}
	if len(heatmap.Points) == 0 {
		return errors.New("heatmap returned no points")
	}
	fmt.Printf("7. Heatmap: %d titik. Lapor lewat chat, biar pocong yang ronda.\n", len(heatmap.Points))
	at(180)
	fmt.Printf("Demo selesai %.1fs\n", time.Since(start).Seconds())
	return nil
}

func (s *simulator) report(sender, text string, lat, lng float64) error {
	if err := s.send(sender, "text", text, "", 0, 0); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return s.send(sender, "pin", "", "", lat, lng)
}

func (s *simulator) issuesNear(lat, lng, delta float64, category string) ([]issue, error) {
	var result struct{ Items []issue }
	path := fmt.Sprintf("/api/issues?category=%s&bbox=%.7f,%.7f,%.7f,%.7f", category, lng-delta, lat-delta, lng+delta, lat+delta)
	err := s.request(http.MethodGet, path, nil, false, &result)
	return result.Items, err
}

func (s *simulator) findDemoSites() (float64, float64, error) {
	lng := 110.406
	for i := 0; i < 18; i++ {
		lat := -7.761 + float64(i)*0.002
		lights, err := s.issuesNear(lat, lng, 0.00035, "lampu_jalan")
		if err != nil {
			return 0, 0, err
		}
		roads, err := s.issuesNear(lat+0.001, lng, 0.00035, "jalan_rusak")
		if err != nil {
			return 0, 0, err
		}
		if len(lights) == 0 && len(roads) == 0 {
			return lat, lng, nil
		}
	}
	return 0, 0, errors.New("no unused demo sites; use a clean development database")
}

func (s *simulator) awaitIssue(lat, lng float64, category, status string, count int) (issue, error) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		items, err := s.issuesNear(lat, lng, 0.00005, category)
		if err != nil {
			return issue{}, err
		}
		if len(items) == 1 && items[0].Status == status && items[0].Count == count {
			return items[0], nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return issue{}, fmt.Errorf("timed out waiting for %s (%s, report_count=%d)", category, status, count)
}
