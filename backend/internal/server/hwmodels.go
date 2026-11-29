package server

import (
	"context"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// hw_models holds every CPU and GPU the store understands, with a score used for "X or better".
//
// GPUs: from the optional price tracker when one is configured (score = 3DMark Steel Nomad), otherwise from the
// seedGPUs map below.
//
// CPUs: a tier list kept here. DRAFT: these scores are a rough relative gaming ranking (Ryzen 7 9800X3D = 100)
// written as a starting point. They are not measured. Staff should check them and fix them on the admin page;
// edits there are kept.

// seedGPUs: approximate 3DMark Steel Nomad scores, used when no tracker is connected. Staff can edit them.
var seedGPUs = map[string]int{
	"RTX 3060 12GB":   2400,
	"RTX 4060":        3000,
	"RTX 4070":        4600,
	"RTX 5060 8GB":    3500,
	"RTX 5070":        5200,
	"RX 6600":         1800,
	"RX 7600":         2300,
	"RX 7800 XT":      4400,
	"RX 9060 XT 16GB": 3700,
}

var cpuTierList = map[string]int{
	// AMD AM5
	"Ryzen 7 9850X3D": 104, "Ryzen 9 9950X3D2": 101, "Ryzen 7 9800X3D": 100, "Ryzen 9 9950X3D": 99, "Ryzen 9 9900X3D": 95,
	"Ryzen 7 7800X3D": 90, "Ryzen 9 7950X3D": 89, "Ryzen 7 7700X3D": 86, "Ryzen 5 7600X3D": 84,
	"Ryzen 9 9950X": 86, "Ryzen 9 9900X": 84, "Ryzen 7 9700X": 83, "Ryzen 5 9600X": 81,
	"Ryzen 9 7950X": 82, "Ryzen 9 7900X": 80, "Ryzen 7 7700X": 79, "Ryzen 9 7900": 78, "Ryzen 7 7700": 77,
	"Ryzen 5 7600X": 76, "Ryzen 5 7600": 74, "Ryzen 5 7500F": 72, "Ryzen 5 7500": 71,
	"Ryzen 7 8700F": 70, "Ryzen 7 8700G": 68, "Ryzen 5 8600G": 64, "Ryzen 5 8400F": 63, "Ryzen 5 8500G": 60,
	// AMD AM4
	"Ryzen 7 5800X3D": 76, "Ryzen 9 5950X": 68, "Ryzen 9 5900XT": 66, "Ryzen 9 5900X": 67, "Ryzen 7 5800XT": 64,
	"Ryzen 7 5800X": 63, "Ryzen 7 5700X": 62, "Ryzen 5 5600X": 60, "Ryzen 5 5600": 59, "Ryzen 7 5700": 58,
	"Ryzen 7 5700G": 57, "Ryzen 5 5600G": 54, "Ryzen 5 5500": 52, "Ryzen 5 5500F": 52,
	"Ryzen 9 3900X": 50, "Ryzen 7 3700X": 47, "Ryzen 5 3600": 45, "Ryzen 5 2600": 35,
	// Intel LGA1851
	"Core Ultra 9 285K": 86, "Core Ultra 7 270K Plus": 85, "Core Ultra 7 265K": 83, "Core Ultra 7 265KF": 83,
	"Core Ultra 9 285": 82, "Core Ultra 7 265": 79, "Core Ultra 7 265F": 79,
	"Core Ultra 5 250K Plus": 78, "Core Ultra 5 250KF Plus": 78, "Core Ultra 5 245K": 76, "Core Ultra 5 245KF": 76,
	"Core Ultra 5 235": 70, "Core Ultra 5 225": 66, "Core Ultra 5 225F": 66,
	// Intel LGA1700
	"Core i9-14900KS": 90, "Core i9-14900K": 88, "Core i9-14900KF": 88, "Core i9-14900": 84, "Core i9-14900F": 84,
	"Core i7-14700K": 85, "Core i7-14700KF": 85, "Core i7-14700": 81, "Core i7-14700F": 81,
	"Core i5-14600K": 79, "Core i5-14600KF": 79, "Core i5-14500": 72, "Core i5-14400": 68, "Core i5-14400F": 68,
	"Core i3-14100": 56, "Core i3-14100F": 56,
	"Core i9-13900K": 87, "Core i7-13700K": 83, "Core i5-13600K": 77, "Core i5-13400F": 66, "Core i5-13400": 66,
	"Core i9-12900K": 78, "Core i7-12700K": 74, "Core i5-12600K": 70, "Core i5-12400F": 62, "Core i5-12400": 62,
	"Core i3-12100F": 50, "Core i3-12100": 50,
	// older Intel
	"Core i5-11400F": 50, "Core i7-10700K": 52, "Core i5-10400F": 44, "Core i5-10400": 44,
}

var (
	reParens  = regexp.MustCompile(`\([^)]*\)`)
	reSpaces  = regexp.MustCompile(`\s+`)
	reGenWord = regexp.MustCompile(`\b\d+(st|nd|rd|th) gen\b`)
	reCoreCnt = regexp.MustCompile(`\b\d+-core\b`)
	reClock   = regexp.MustCompile(`@.*$`)
	reVRAM    = regexp.MustCompile(`\s(\d+)\s?gb$`)
)

func squash(s string) string { return strings.TrimSpace(reSpaces.ReplaceAllString(s, " ")) }

// normalizeCPU turns both tier-list names and Windows names into the same key.
// "12th Gen Intel(R) Core(TM) i5-12400F" and "Core i5-12400F" -> "i5-12400f";
// "AMD Ryzen 5 5600X 6-Core Processor" -> "ryzen 5 5600x".
func normalizeCPU(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("(r)", "", "(tm)", "", "®", "", "™", "").Replace(s)
	s = reClock.ReplaceAllString(s, "")
	s = reParens.ReplaceAllString(s, "")
	s = reGenWord.ReplaceAllString(s, "")
	s = reCoreCnt.ReplaceAllString(s, "")
	s = strings.NewReplacer("with radeon graphics", "", "with radeon vega graphics", "").Replace(s)
	words := strings.Fields(s)
	out := words[:0]
	for _, w := range words {
		switch w {
		case "amd", "intel", "core", "processor", "cpu":
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// normalizeGPU: "NVIDIA GeForce RTX 3060 Ti" -> "rtx 3060 ti", "AMD Radeon RX 6700 XT" -> "rx 6700 xt",
// "Intel(R) Arc(TM) B580 Graphics" -> "arc b580".
func normalizeGPU(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("(r)", "", "(tm)", "", "®", "", "™", "").Replace(s)
	s = reParens.ReplaceAllString(s, "")
	words := strings.Fields(s)
	out := words[:0]
	for _, w := range words {
		switch w {
		case "nvidia", "geforce", "amd", "radeon", "intel", "graphics", "series":
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// gpuModelKey splits a model name like "RTX 3060 12GB" or "RTX 2080 Ti 22GB (modified)" into ("rtx 3060", 12).
func gpuModelKey(name string) (string, *int) {
	k := normalizeGPU(name)
	if m := reVRAM.FindStringSubmatch(k); m != nil {
		v, _ := strconv.Atoi(m[1])
		return squash(strings.TrimSuffix(k, m[0])), &v
	}
	return k, nil
}

// SyncModels adds missing CPUs from the tier list and refreshes GPUs: from the tracker when one is connected,
// otherwise from seedGPUs. Admin-set scores are kept.
func (s *Server) SyncModels(ctx context.Context) error {
	type gpuRow struct {
		name     string
		score    *int
		usedCard *int
	}
	var gpus []gpuRow
	source := "seed"
	if s.tracker != nil {
		source = "tracker"
		rows, err := s.tracker.Query(ctx, `
			SELECT g.name, b.score, NULL::int FROM component_groups g
			LEFT JOIN gpu_benchmarks b ON b.group_id = g.id AND b.test = 'steel_nomad'
			WHERE g.category = 'gpu'
			UNION ALL
			SELECT u.name, b.score, u.id FROM used_cards u
			LEFT JOIN gpu_benchmarks b ON b.used_card_id = u.id AND b.test = 'steel_nomad'`)
		if err != nil {
			return err
		}
		gpus, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (gpuRow, error) {
			var g gpuRow
			err := r.Scan(&g.name, &g.score, &g.usedCard)
			return g, err
		})
		if err != nil {
			return err
		}
	} else {
		for name, score := range seedGPUs {
			sc := score
			gpus = append(gpus, gpuRow{name: name, score: &sc})
		}
	}
	// A card can be both a new-card group and a used card. Keep one row per (key, vram).
	type kv struct {
		key  string
		vram int
	}
	merged := map[kv]*gpuRow{}
	order := []kv{}
	for i := range gpus {
		g := gpus[i]
		key, vram := gpuModelKey(g.name)
		id := kv{key, -1}
		if vram != nil {
			id.vram = *vram
		}
		// a used card with no size in its name joins a same-chip group that has one
		if g.usedCard != nil && vram == nil {
			for k := range merged {
				if k.key == key {
					id = k
				}
			}
		}
		if m, ok := merged[id]; ok {
			if m.usedCard == nil {
				m.usedCard = g.usedCard
			}
			if m.score == nil {
				m.score = g.score
			}
			continue
		}
		merged[id] = &g
		order = append(order, id)
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, id := range order {
			g := merged[id]
			key, vram := gpuModelKey(g.name)
			// source 'admin' rows keep their admin-set score
			if _, err := tx.Exec(ctx, `
				INSERT INTO hw_models (kind, name, match_key, vram_gb, score, source, tracker_used_card_id)
				VALUES ('gpu', $1, $2, $3, $4, $5, $6)
				ON CONFLICT (kind, name) DO UPDATE SET match_key = EXCLUDED.match_key, vram_gb = EXCLUDED.vram_gb,
				    score = CASE WHEN hw_models.source = 'admin' THEN hw_models.score ELSE EXCLUDED.score END,
				    tracker_used_card_id = EXCLUDED.tracker_used_card_id`,
				g.name, key, vram, g.score, source, g.usedCard); err != nil {
				return err
			}
		}
		for name, score := range cpuTierList {
			if _, err := tx.Exec(ctx, `INSERT INTO hw_models (kind, name, match_key, score, source)
				VALUES ('cpu', $1, $2, $3, 'tier_list') ON CONFLICT (kind, name) DO NOTHING`,
				name, normalizeCPU(name), score); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	log.Printf("models synced: %d gpus, %d tier-list cpus", len(order), len(cpuTierList))
	return nil
}

// ---------------------------------------------------------------------------
// routes

type hwModel struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Score  *int   `json:"score"`
	Source string `json:"source"`
}

func (s *Server) listModels(ctx context.Context, kind string, scoredOnly bool) ([]hwModel, error) {
	q := `SELECT id, kind, name, score, source FROM hw_models WHERE ($1 = '' OR kind = $1)`
	if scoredOnly {
		q += ` AND score IS NOT NULL`
	}
	q += ` ORDER BY kind, score DESC NULLS FIRST, name`
	rows, err := s.db.Query(ctx, q, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[hwModel])
}

// handleModels is the public pick-list: scored models only.
func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "cpu" && kind != "gpu" {
		fail(w, badRequest("kind must be cpu or gpu"))
		return
	}
	list, err := s.listModels(r.Context(), kind, true)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"models": list})
}

func (s *Server) handleAdminModels(w http.ResponseWriter, r *http.Request) {
	list, err := s.listModels(r.Context(), r.URL.Query().Get("kind"), false)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"models": list})
}

// handleAdminSetModel adds a model or changes its score. Name is the plain model, e.g. "Ryzen 5 5600" or "RTX 4060".
func (s *Server) handleAdminSetModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    *int   `json:"id"`
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Score int    `json:"score"`
	}
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Name = squash(in.Name)
	if in.Score <= 0 || in.Score > 100000 {
		fail(w, badRequest("a score from 1 to 100000 is needed"))
		return
	}
	if in.ID != nil {
		tag, err := s.db.Exec(r.Context(), `UPDATE hw_models SET score = $2, source = 'admin' WHERE id = $1`, *in.ID, in.Score)
		if err != nil {
			fail(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			fail(w, notFound())
			return
		}
		ok(w)
		return
	}
	if (in.Kind != "cpu" && in.Kind != "gpu") || in.Name == "" {
		fail(w, badRequest("kind (cpu or gpu), name and score are needed"))
		return
	}
	key, vram := normalizeCPU(in.Name), (*int)(nil)
	if in.Kind == "gpu" {
		key, vram = gpuModelKey(in.Name)
	}
	_, err := s.db.Exec(r.Context(), `INSERT INTO hw_models (kind, name, match_key, vram_gb, score, source)
		VALUES ($1, $2, $3, $4, $5, 'admin')
		ON CONFLICT (kind, name) DO UPDATE SET score = EXCLUDED.score, source = 'admin'`,
		in.Kind, in.Name, key, vram, in.Score)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w)
}
