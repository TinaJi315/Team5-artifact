package server

import "testing"

func TestNormalizeCPU(t *testing.T) {
	cases := map[string]string{
		// Windows names (Win32_Processor.Name) -> same key as the tier list name
		"AMD Ryzen 5 5600X 6-Core Processor":        "ryzen 5 5600x",
		"AMD Ryzen 7 5800X3D 8-Core Processor":      "ryzen 7 5800x3d",
		"AMD Ryzen 5 5600G with Radeon Graphics":    "ryzen 5 5600g",
		"12th Gen Intel(R) Core(TM) i5-12400F":      "i5-12400f",
		"13th Gen Intel(R) Core(TM) i7-13700K":      "i7-13700k",
		"Intel(R) Core(TM) i5-10400F CPU @ 2.90GHz": "i5-10400f",
		"Intel(R) Core(TM) Ultra 7 265K":            "ultra 7 265k",
		// tier list / tracker names
		"Ryzen 5 5600X":              "ryzen 5 5600x",
		"Core i5-12400F":             "i5-12400f",
		"Core Ultra 5 250K Plus":     "ultra 5 250k plus",
		"Ryzen 7 5800XT (no cooler)": "ryzen 7 5800xt",
	}
	for in, want := range cases {
		if got := normalizeCPU(in); got != want {
			t.Errorf("normalizeCPU(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEveryTierListCPUHasUniqueKey(t *testing.T) {
	seen := map[string]string{}
	for name := range cpuTierList {
		k := normalizeCPU(name)
		if other, dup := seen[k]; dup {
			t.Errorf("%q and %q share key %q", name, other, k)
		}
		seen[k] = name
	}
}

func TestNormalizeGPU(t *testing.T) {
	cases := map[string]string{
		"NVIDIA GeForce RTX 3060 Ti":     "rtx 3060 ti",
		"NVIDIA GeForce RTX 4070 SUPER":  "rtx 4070 super",
		"AMD Radeon RX 6700 XT":          "rx 6700 xt",
		"AMD Radeon(TM) RX 9070 XT":      "rx 9070 xt",
		"Intel(R) Arc(TM) B580 Graphics": "arc b580",
	}
	for in, want := range cases {
		if got := normalizeGPU(in); got != want {
			t.Errorf("normalizeGPU(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGPUModelKey(t *testing.T) {
	type kv struct {
		key  string
		vram int // 0 = not in name
	}
	cases := map[string]kv{
		"RTX 3060 12GB":               {"rtx 3060", 12},
		"RTX 3060 Ti":                 {"rtx 3060 ti", 0},
		"RTX 2080 Ti 22GB (modified)": {"rtx 2080 ti", 22},
		"RX 9060 XT 16GB":             {"rx 9060 xt", 16},
		"Arc B580 12GB":               {"arc b580", 12},
		"RTX 4070 Super":              {"rtx 4070 super", 0},
	}
	for in, want := range cases {
		k, v := gpuModelKey(in)
		got := kv{k, 0}
		if v != nil {
			got.vram = *v
		}
		if got != want {
			t.Errorf("gpuModelKey(%q) = %+v, want %+v", in, got, want)
		}
	}
}
