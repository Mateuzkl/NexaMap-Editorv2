package mapedit

import (
	"math"
	"math/rand/v2"
)

// areaMask uses local coordinates. Cells outside the marquee never participate
// in generation. Route marks the clear centerline of trails and passages.
type areaMask struct {
	w, h        int
	open, route []bool
	rng         *rand.Rand
}

func (a *areaMask) inside(x, y int) bool { return x >= 0 && x < a.w && y >= 0 && y < a.h }
func (a *areaMask) free(x, y int) bool   { return a.inside(x, y) && a.open[y*a.w+x] }

func (a *areaMask) stamp(cx, cy, rx, ry int, round bool) {
	for y := max(1, cy-ry); y <= min(a.h-2, cy+ry); y++ {
		for x := max(1, cx-rx); x <= min(a.w-2, cx+rx); x++ {
			dx, dy := x-cx, y-cy
			if round && (dx*dx*ry*ry+dy*dy*rx*rx) > rx*rx*ry*ry {
				continue
			}
			a.open[y*a.w+x] = true
		}
	}
}

// The connecting line takes cardinal steps even along a diagonal so it can
// never squeeze through the meeting point of two solid corners.
func (a *areaMask) connect(p, q roomPoint, width int, angular bool) {
	horizontal := a.rng.IntN(2) == 0
	for {
		a.stamp(p.x, p.y, width, width, !angular)
		i := p.y*a.w + p.x
		a.open[i], a.route[i] = true, true
		if p == q {
			return
		}
		if !angular {
			horizontal = a.rng.IntN(2) == 0
		}
		switch {
		case p.y == q.y || (horizontal && p.x != q.x):
			if p.x < q.x {
				p.x++
			} else {
				p.x--
			}
		case p.y < q.y:
			p.y++
		default:
			p.y--
		}
	}
}

func distance2(p, q roomPoint) int {
	dx, dy := p.x-q.x, p.y-q.y
	return dx*dx + dy*dy
}

// Place chambers in jittered cells and link each to the closest earlier
// chamber. Caves get an extra pass to round off the rock between chambers.
func (a *areaMask) chambers(scale int, entry roomPoint, cave bool) {
	cols, rows := max(1, (a.w-2+scale/2)/scale), max(1, (a.h-2+scale/2)/scale)
	centers := []roomPoint{}
	for row := range rows {
		for col := range cols {
			if len(centers) > 0 && cols*rows > 4 && a.rng.IntN(7) == 0 {
				continue
			}
			axis := func(i, n, span int) (int, int) {
				start, stop := 1+i*(span-2)/n, 1+(i+1)*(span-2)/n
				size := stop - start
				radius := max(1, (size-2)/2-a.rng.IntN(max(1, size/5)))
				if cave {
					radius += a.rng.IntN(2)
				}
				center := (start+stop)/2 + a.rng.IntN(max(1, size/3)) - size/6
				return max(2, min(center, span-3)), radius
			}
			x, rx := axis(col, cols, a.w)
			y, ry := axis(row, rows, a.h)
			center := roomPoint{x, y}
			a.stamp(x, y, rx, ry, cave)
			if cave {
				for range 4 {
					a.stamp(x+a.rng.IntN(rx*2+1)-rx, y+a.rng.IntN(ry*2+1)-ry, max(1, rx/2), max(1, ry/2), true)
				}
			} else {
				// Add a smaller offset wing to vary the footprint of each room.
				a.stamp(x+(2*a.rng.IntN(2)-1)*rx, y+(2*a.rng.IntN(2)-1)*ry, max(1, rx/2), max(1, ry/2), false)
			}
			if len(centers) > 0 {
				near := closestCenter(centers, center)
				a.connect(center, near, 1, !cave)
			}
			centers = append(centers, center)
		}
	}
	a.connect(entry, closestCenter(centers, entry), 1, !cave)
	if cave {
		a.smooth()
	}
}

func closestCenter(points []roomPoint, p roomPoint) roomPoint {
	best := points[0]
	for _, q := range points[1:] {
		if distance2(p, q) < distance2(p, best) {
			best = q
		}
	}
	return best
}

// Smooth interpolated value noise, with a second octave for smaller outcrops.
func (a *areaMask) noise(step int) []float64 {
	cols := a.w/step + 2
	nodes := make([]float64, cols*(a.h/step+2))
	for i := range nodes {
		nodes[i] = a.rng.Float64()
	}
	lerp := func(u, v, f float64) float64 { return u + (v-u)*f*f*(3-2*f) }
	out := make([]float64, len(a.open))
	for i := range out {
		x, y := i%a.w, i/a.w
		k := y/step*cols + x/step
		u, v := float64(x%step)/float64(step), float64(y%step)/float64(step)
		out[i] = lerp(lerp(nodes[k], nodes[k+1], u), lerp(nodes[k+cols], nodes[k+cols+1], u), v)
	}
	return out
}

// A standalone mountain has an irregular ellipse of rock, surrounded by
// enough open ground for the RME cliff pieces and a perimeter path.
func (a *areaMask) peak(scale int) {
	step := max(2, min(a.w, a.h)/4)
	coarse, fine := a.noise(step), a.noise(max(2, step/3))
	radius := .43 + float64(scale)/80
	for i := range a.open {
		x, y := i%a.w, i/a.w
		edge := min(x, y, a.w-1-x, a.h-1-y)
		dx := (2*float64(x) - float64(a.w-1)) / float64(a.w-2)
		dy := (2*float64(y) - float64(a.h-1)) / float64(a.h-2)
		r := radius + (coarse[i]-.5)*.52 + (fine[i]-.5)*.18
		a.route[i] = edge == 0
		a.open[i] = edge < 2 || dx*dx+dy*dy > r*r
	}
	a.smooth()
	cx, cy := a.w/2, a.h/2
	a.open[cy*a.w+cx] = false
}

func (a *areaMask) outdoors(scale int, entry roomPoint, forest bool) {
	step := max(3, min(scale, min(a.w, a.h)/2))
	large, small := a.noise(step), a.noise(max(2, step/3))
	// Normalize the heights over this particular selection to avoid an
	// entirely flat plain or solid rock on small boxes.
	var mean float64
	for i := range large {
		large[i] = large[i]*.72 + small[i]*.28
		mean += large[i]
	}
	mean /= float64(len(large))
	if forest {
		mean += .105
	}
	for i, h := range large {
		a.open[i] = h < mean
	}
	a.smooth()
	vertical := entry.y == 0 || entry.y == a.h-1
	width, depth := a.w, a.h
	if !vertical {
		width, depth = depth, width
	}
	phase := a.rng.Float64() * 2 * math.Pi
	last := entry
	for v := range depth {
		t := float64(v) / float64(depth-1)
		u := width/2 + int(math.Sin(phase+2*math.Pi*t)*math.Sin(math.Pi*t)*float64(width)*.26)
		p := roomPoint{u, v}
		if entry.y == a.h-1 {
			p.y = depth - 1 - v
		}
		if !vertical {
			p = roomPoint{v, u}
			if entry.x == a.w-1 {
				p.x = depth - 1 - v
			}
		}
		a.connect(last, p, 1, false)
		last = p
	}
}

func (a *areaMask) smooth() {
	next := make([]bool, len(a.open))
	for i, was := range a.open {
		x, y := i%a.w, i/a.w
		if x == 0 || x == a.w-1 || y == 0 || y == a.h-1 {
			next[i] = was
			continue
		}
		count := 0
		for _, d := range neighbors8 {
			if a.free(x+d[0], y+d[1]) {
				count++
			}
		}
		next[i] = a.route[i] || count >= 5 || (was && count >= 3)
	}
	a.open = next
}

// Seal unreachable pockets left by smoothing or the noise threshold.
func (a *areaMask) connected(entry roomPoint) {
	i := entry.x + entry.y*a.w
	queue := []int{i}
	visited := make([]bool, len(a.open))
	visited[i] = true
	for head := 0; head < len(queue); head++ {
		k := queue[head]
		for _, d := range orthogonalSteps {
			x, y := k%a.w+d[0], k/a.w+d[1]
			j := y*a.w + x
			if a.free(x, y) && !visited[j] {
				visited[j] = true
				queue = append(queue, j)
			}
		}
	}
	a.open = visited
}
