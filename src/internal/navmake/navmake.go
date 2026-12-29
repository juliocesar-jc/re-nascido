// Package navmake makes the walkability grids the bots use (internal/nav), on the player's PC and out of the player's
// own game. We carry none of the game's maps: only the list of which files of the game have the ground of each one.
package navmake

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"renascido/internal/pak"
)

// Walkability grids from the game's terrain collision (see docs/navigation.md).
const (
	cell  = 0.5
	upNY  = 0.65
	wallR = 0.3 // character capsule radius: a wall on a cell border blocks both cells
)

// Mesh is one collision mesh.
type Mesh struct {
	V [][3]float64
	T [][3]int
}

// ReadMCOL reads an MCOL/BVHM file: vertices start 32 bytes after the vertex offset (2 header rows);
// triangle record 0 is a dummy.
func ReadMCOL(d []byte) (*Mesh, error) {
	if len(d) < 0x78 || string(d[0x20:0x24]) != "BVHM" {
		return nil, fmt.Errorf("not BVHM")
	}
	nv := int(binary.LittleEndian.Uint32(d[0x24:]))
	nt := int(binary.LittleEndian.Uint32(d[0x28:]))
	vo := binary.LittleEndian.Uint64(d[0x48+8:])
	to := binary.LittleEndian.Uint64(d[0x48+16:])
	size := uint64(len(d))
	if vo > size || to > size || vo+32+uint64(nv)*16 > size || to+uint64(nt)*64 > size {
		return nil, fmt.Errorf("truncated")
	}
	m := &Mesh{}
	for i := 0; i < nv; i++ {
		o := int(vo) + 32 + i*16
		var v [3]float64
		for k := 0; k < 3; k++ {
			v[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(d[o+4*k:])))
		}
		m.V = append(m.V, v)
	}
	for i := 1; i < nt; i++ {
		o := int(to) + i*64
		t := [3]int{int(binary.LittleEndian.Uint32(d[o+4:])), int(binary.LittleEndian.Uint32(d[o+8:])),
			int(binary.LittleEndian.Uint32(d[o+12:]))}
		if t[0] >= nv || t[1] >= nv || t[2] >= nv {
			return nil, fmt.Errorf("index out of range")
		}
		m.T = append(m.T, t)
	}
	return m, nil
}

type key struct{ x, z int }

func fl(v float64) int { return int(math.Floor(v)) }

// Rasterize turns meshes into standable floor heights per 0.5 m cell.
func Rasterize(meshes []*Mesh) map[key][]float64 {
	floors := map[key][]float64{}
	walls := map[key][][2]float64{}
	for _, m := range meshes {
		for _, t := range m.T {
			A, B, C := m.V[t[0]], m.V[t[1]], m.V[t[2]]
			e1 := [3]float64{B[0] - A[0], B[1] - A[1], B[2] - A[2]}
			e2 := [3]float64{C[0] - A[0], C[1] - A[1], C[2] - A[2]}
			n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
			ln := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			if !(ln > 1e-9) {
				continue
			}
			ny := n[1] / ln
			if ny <= -upNY {
				ny = 0 // down-facing (ceilings/undersides) -> walls
			}
			x0, x1 := math.Min(A[0], math.Min(B[0], C[0])), math.Max(A[0], math.Max(B[0], C[0]))
			z0, z1 := math.Min(A[2], math.Min(B[2], C[2])), math.Max(A[2], math.Max(B[2], C[2]))
			ix0, ix1, iz0, iz1 := fl(x0/cell), fl(x1/cell), fl(z0/cell), fl(z1/cell)
			if (ix1-ix0+1)*(iz1-iz0+1) > 40000 {
				continue
			}
			if ny >= upNY {
				d00 := (B[0]-A[0])*(C[2]-A[2]) - (C[0]-A[0])*(B[2]-A[2])
				if math.Abs(d00) < 1e-12 {
					continue
				}
				any := false
				for ix := ix0; ix <= ix1; ix++ {
					X := (float64(ix) + 0.5) * cell
					for iz := iz0; iz <= iz1; iz++ {
						Z := (float64(iz) + 0.5) * cell
						l1 := ((X-A[0])*(C[2]-A[2]) - (C[0]-A[0])*(Z-A[2])) / d00
						l2 := ((B[0]-A[0])*(Z-A[2]) - (X-A[0])*(B[2]-A[2])) / d00
						if l1 >= -1e-6 && l2 >= -1e-6 && l1+l2 <= 1+1e-6 {
							any = true
							floors[key{ix, iz}] = append(floors[key{ix, iz}], A[1]+l1*(B[1]-A[1])+l2*(C[1]-A[1]))
						}
					}
				}
				if !any { // tiny triangle: credit the cell of its centroid
					cx, cz := (A[0]+B[0]+C[0])/3, (A[2]+B[2]+C[2])/3
					k := key{fl(cx / cell), fl(cz / cell)}
					floors[k] = append(floors[k], (A[1]+B[1]+C[1])/3)
				}
				continue
			}
			y0, y1 := math.Min(A[1], math.Min(B[1], C[1])), math.Max(A[1], math.Max(B[1], C[1]))
			cells := map[key]bool{}
			for _, e := range [3][2][3]float64{{A, B}, {B, C}, {C, A}} {
				px, pz, qx, qz := e[0][0], e[0][2], e[1][0], e[1][2]
				L2 := (qx-px)*(qx-px) + (qz-pz)*(qz-pz)
				for ix := fl((math.Min(px, qx) - wallR) / cell); ix <= fl((math.Max(px, qx)+wallR)/cell); ix++ {
					for iz := fl((math.Min(pz, qz) - wallR) / cell); iz <= fl((math.Max(pz, qz)+wallR)/cell); iz++ {
						cx, cz := (float64(ix)+0.5)*cell, (float64(iz)+0.5)*cell
						u := 0.0
						if L2 >= 1e-12 {
							u = math.Max(0, math.Min(1, ((cx-px)*(qx-px)+(cz-pz)*(qz-pz))/L2))
						}
						dx, dz := px+(qx-px)*u-cx, pz+(qz-pz)*u-cz
						if dx*dx+dz*dz < wallR*wallR {
							cells[key{ix, iz}] = true
						}
					}
				}
			}
			for k := range cells {
				walls[k] = append(walls[k], [2]float64{y0, y1})
			}
		}
	}
	out := map[key][]float64{}
	for k, hs := range floors {
		sort.Float64s(hs)
		var merged []float64
		start := math.NaN()
		for _, h := range hs { // cluster relative to the cluster's lowest height
			if math.IsNaN(start) || h-start > 0.25 {
				merged = append(merged, h)
				start = h
			} else {
				merged[len(merged)-1] = math.Max(merged[len(merged)-1], h)
			}
		}
		var stand []float64
		for _, h := range merged {
			blocked := false
			for _, w := range walls[k] {
				if w[0] < h+1.7 && w[1] > h+0.35 {
					blocked = true
					break
				}
			}
			for _, h2 := range merged {
				if h2-h > 0.35 && h2-h < 1.7 {
					blocked = true
					break
				}
			}
			if !blocked {
				stand = append(stand, round2(h))
			}
		}
		if len(stand) > 0 {
			out[k] = stand
		}
	}
	return out
}

func round2(h float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(h, 'f', 2, 64), 64)
	return v
}

// Ground is a map and the files of the game with its terrain collision, by the hashes of their names (pak.ID).
type Ground struct {
	Name  string
	Files []uint64
}

// Grounds are the game's maps. "RE-Nascido tools mcolpaths" (a developer build) finds the files again.
var Grounds = []Ground{
	{"RE2_st4_Police", []uint64{
		0x8ee1cf59889ccaf2, 0x002d0a414144c644, 0x2c14afe9cacde305, 0x632b1cc8ddc1ac17, 0x630f01a75891692f,
		0xb914c7b361d86623, 0xec3efbce965ad5fe, 0xb28004adf02790d2, 0x944b9c5a985e133b, 0x6688477ecc03c3b1,
		0x1585be0c25b476d6,
	}},
	{"RE3_st01_Playground", []uint64{
		0x9e459c8f4de196ea, 0xc1dd8a28d2bf62cf,
	}},
	{"RE3_st01_UpTown", []uint64{
		0xac47b017c11ebb7b, 0xd64a5607f168704a, 0xe65c41b42224ea7d, 0x25bc9703730f9ac5, 0xd07a6d8efd7b4939,
		0x6b8be79266d02c66, 0x8551206d5dc40989, 0x3d5ed04a4a51d91a, 0xf89e8fbc1e4dfa4d, 0x55fbb91a0710e79b,
		0x5190688ad8b3db9c, 0x0cb3927da906caab,
	}},
	{"RE7_Chapter3", []uint64{
		0x58e2aff94e9c3ec6, 0x5cf0b63fc34c26ef, 0x760d2b62fa98323f, 0x12bce5419a3e4a6d, 0xceb50859d5d52ef1,
		0x2d5f33b21a403544, 0x89729433cf30c425, 0x9003989aeb23078c, 0x4ce5a37e482e83f1,
	}},
	{"RE8_VL", []uint64{
		0x25dd8c08728779ab, 0x40510ab918692b3b, 0x9adc2616cd497b62, 0x7d3f0580c4e7567e,
	}},
}

// ErrGame: the game's files are not the ones we know.
var ErrGame = errors.New("os mapas dos bots não puderam ser montados, porque os arquivos deste jogo não são os que o programa conhece")

const index = "index.json"

// Ready says whether every grid is in dir. The index is written last, so a job cut short does not count.
func Ready(dir string) bool {
	for _, g := range Grounds {
		if _, err := os.Stat(filepath.Join(dir, file(g.Name))); err != nil {
			return false
		}
	}
	_, err := os.Stat(filepath.Join(dir, index))
	return err == nil
}

func file(name string) string { return "map_" + name + ".json" }

// Make writes the grids that bots need into dir, out of the game's archive. It takes a moment, and only the first time.
func Make(archive, dir string) error {
	if Ready(dir) {
		return nil
	}
	p, err := pak.Open(archive)
	if err != nil {
		return fmt.Errorf("os mapas dos bots não puderam ser montados: %w", err)
	}
	defer p.Close()
	where := make(map[uint64]pak.Entry, len(p.Entries))
	for _, e := range p.Entries {
		where[uint64(e.HashUpper)<<32|uint64(e.HashLower)] = e
	}
	made := map[string][]byte{}
	var list []map[string]any
	for _, g := range Grounds {
		var meshes []*Mesh
		var names []string
		for _, id := range g.Files {
			e, ok := where[id]
			if !ok {
				return ErrGame
			}
			b, err := p.Read(e, 0)
			if err != nil {
				return ErrGame
			}
			m, err := ReadMCOL(b)
			if err != nil {
				return ErrGame
			}
			meshes = append(meshes, m)
			names = append(names, fmt.Sprintf("%08x_%08x.mcol", uint32(id), uint32(id>>32)))
		}
		grid, about, err := build(g.Name, names, meshes)
		if err != nil {
			return ErrGame
		}
		made[file(g.Name)] = grid
		list = append(list, about)
	}
	if made[index], err = json.MarshalIndent(list, "", " "); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, g := range Grounds {
		if err := write(filepath.Join(dir, file(g.Name)), made[file(g.Name)]); err != nil {
			return err
		}
	}
	return write(filepath.Join(dir, index), made[index])
}

func write(path string, b []byte) error {
	if err := os.WriteFile(path+".novo", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".novo", path)
}

// build makes one grid file and its line in the index.
func build(name string, files []string, meshes []*Mesh) ([]byte, map[string]any, error) {
	mn := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	mx := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range meshes {
		if len(m.T) == 0 {
			continue
		}
		for _, v := range m.V {
			for k := 0; k < 3; k++ {
				mn[k], mx[k] = math.Min(mn[k], v[k]), math.Max(mx[k], v[k])
			}
		}
	}
	floors := Rasterize(meshes)
	if len(floors) == 0 {
		return nil, nil, errors.New("no floor")
	}
	fm := make(map[string][]float64, len(floors))
	for k, v := range floors {
		fm[fmt.Sprintf("%d,%d", k.x, k.z)] = v
	}
	bbox := [][3]float64{mn, mx}
	b, err := json.Marshal(map[string]any{"name": name, "cell": cell, "bbox": bbox, "files": files, "floors": fm})
	return b, map[string]any{"name": name, "file": file(name), "bbox": bbox, "cells": len(fm)}, err
}
