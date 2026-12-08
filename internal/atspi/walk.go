package atspi

import (
	"context"
	"sort"
	"sync"
	"time"
)

// MaxInFlight bounds concurrent D-Bus calls during the walk.
const MaxInFlight = 16

// CrossBusTimeout is the per-call timeout used for objects that live on a bus
// other than the frame's own bus (for example a WebKit web process).
const CrossBusTimeout = time.Second

// ExtentsDeadline bounds the extents pass after the walk. It is separate from
// the walk deadline, so a walk that hits its deadline still yields elements.
const ExtentsDeadline = 2 * time.Second

// Element is one filtered object with its window-relative extents.
type Element struct {
	Ref    Ref
	Role   uint32
	States []uint32
	Ext    Extents
	offX   int32
	offY   int32
	slow   bool
}

// Rules are the per-application survivor and traversal adjustments derived
// from the config file.
type Rules struct {
	HideRoles    map[uint32]bool
	ShowRoles    map[uint32]bool
	DescendRoles map[uint32]bool
	MinSize      int32
}

// allZeroStates reports whether every word of the state bitset is zero, which
// some toolkits return for intermediate accessibles that are not yet described.
func allZeroStates(states []uint32) bool {
	for _, s := range states {
		if s != 0 {
			return false
		}
	}
	return true
}

// shouldDescend reports whether Walk must recurse into a node. SHOWING nodes
// always descend. A non-SHOWING node still descends when its state set is all
// zeros or its role is a structural wrapper (filler, panel, scroll pane,
// viewport, document frame or document web) that hides the content below it.
// Any other non-SHOWING node prunes.
func shouldDescend(states []uint32, role uint32) bool {
	return shouldDescendRules(states, role, nil)
}

func shouldDescendRules(states []uint32, role uint32, extra map[uint32]bool) bool {
	if HasState(states, StateShowing) {
		return true
	}
	if allZeroStates(states) {
		return true
	}
	switch role {
	case RoleFiller, RolePanel, RoleScrollPane, RoleViewport, RoleDocumentFrame, RoleDocumentWeb:
		return true
	}
	return extra[role]
}

func roleExcluded(role uint32) bool {
	for _, r := range ExcludedRoles {
		if r == role {
			return true
		}
	}
	return false
}

// keep reports whether a node becomes a hint survivor under the rules.
func keep(showing bool, states []uint32, role uint32, rules Rules) bool {
	if !showing || rules.HideRoles[role] {
		return false
	}
	if rules.ShowRoles[role] {
		return true
	}
	return !roleExcluded(role) && HasState(states, StateSensitive)
}

// needsAction reports whether a kept element must also report an action to
// become a hint: text-like roles do, unless a per-app show_roles rule names
// the role explicitly.
func needsAction(role uint32, rules Rules) bool {
	return TextLikeRoles[role] && !rules.ShowRoles[role]
}

// filterMinSize drops elements smaller than min on either side.
func filterMinSize(in []Element, min int32) []Element {
	if min <= 0 {
		return in
	}
	out := in[:0]
	for _, e := range in {
		if e.Ext.W >= min && e.Ext.H >= min {
			out = append(out, e)
		}
	}
	return out
}

// childOffset accumulates the window-coordinate origin of a cross-bus host
// node. Same-bus children inherit the parent offset unchanged; a child reached
// across a bus boundary adds the host node's own origin.
func childOffset(offX, offY int32, host Extents, cross bool) (int32, int32) {
	if !cross {
		return offX, offY
	}
	return offX + host.X, offY + host.Y
}

type limiter struct {
	sem chan struct{}
}

func newLimiter(n int) *limiter { return &limiter{sem: make(chan struct{}, n)} }

func (l *limiter) acquire() { l.sem <- struct{}{} }
func (l *limiter) release() { <-l.sem }

// Walk visits the frame subtree in parallel (at most MaxInFlight calls) and
// returns the clickable elements: SHOWING and SENSITIVE, with a role that is
// not a container or static text, and a non-zero rectangle inside the window.
// Extents reported across a bus boundary are re-based onto the top window.
func Walk(parent context.Context, conn *Conn, frame Ref, winW, winH int32, deadline time.Duration, rules Rules) ([]Element, error) {
	ctx, cancel := context.WithTimeout(parent, deadline)
	defer cancel()
	lim := newLimiter(MaxInFlight)
	slow := &Conn{c: conn.c, perCall: CrossBusTimeout}
	var mu sync.Mutex
	var survivors []Element
	var wg sync.WaitGroup
	// seen stops loops: a cross-bus back-reference (or a buggy tree) must not
	// make the walk revisit nodes until the deadline.
	seen := map[string]bool{frame.Key(): true}
	firstVisit := func(r Ref) bool {
		mu.Lock()
		defer mu.Unlock()
		if seen[r.Key()] {
			return false
		}
		seen[r.Key()] = true
		return true
	}

	connFor := func(name string) *Conn {
		if name == frame.Name {
			return conn
		}
		return slow
	}

	var visit func(ref Ref, parentName string, offX, offY int32)
	visit = func(ref Ref, parentName string, offX, offY int32) {
		if ctx.Err() != nil {
			return
		}
		cn := connFor(ref.Name)
		lim.acquire()
		children, err := cn.Children(ctx, ref)
		lim.release()
		if err != nil {
			return
		}

		crossHop := false
		for _, ch := range children {
			if ch.Name != ref.Name {
				crossHop = true
				break
			}
		}
		var host Extents
		if crossHop {
			lim.acquire()
			host, _ = cn.GetExtents(ctx, ref, CoordWindow)
			lim.release()
		}

		for _, ch := range children {
			if ctx.Err() != nil {
				return
			}
			if !firstVisit(ch) {
				continue
			}
			wg.Add(1)
			go func(ch Ref) {
				defer wg.Done()
				ccn := connFor(ch.Name)
				lim.acquire()
				states, err := ccn.State(ctx, ch)
				lim.release()
				if err != nil {
					return
				}
				showing := HasState(states, StateShowing)
				var role uint32
				if showing || !allZeroStates(states) {
					lim.acquire()
					role, err = ccn.Role(ctx, ch)
					lim.release()
					if err != nil {
						return
					}
				}
				cx, cy := childOffset(offX, offY, host, ch.Name != ref.Name)
				kept := keep(showing, states, role, rules)
				if kept && needsAction(role, rules) {
					lim.acquire()
					kept = ccn.NActions(ctx, ch) > 0
					lim.release()
				}
				if kept {
					mu.Lock()
					survivors = append(survivors, Element{
						Ref: ch, Role: role, States: states,
						offX: cx, offY: cy, slow: ch.Name != frame.Name,
					})
					mu.Unlock()
				}
				if shouldDescendRules(states, role, rules.DescendRoles) {
					visit(ch, ref.Name, cx, cy)
				}
			}(ch)
		}
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		visit(frame, frame.Name, 0, 0)
	}()
	wg.Wait()

	// The walk ctx may already be expired: give extents their own budget so a
	// slow walk yields partial results instead of zero elements.
	ectx, ecancel := context.WithTimeout(parent, ExtentsDeadline)
	defer ecancel()
	attachExtents(ectx, conn, slow, survivors, lim)
	survivors = filterMinSize(survivors, rules.MinSize)
	return Hygiene(survivors, winW, winH), nil
}

// attachExtents fills Ext for each element in parallel through lim, adding the
// accumulated cross-bus origin.
func attachExtents(ctx context.Context, conn, slow *Conn, elems []Element, lim *limiter) {
	var wg sync.WaitGroup
	for i := range elems {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			cn := conn
			if elems[i].slow {
				cn = slow
			}
			lim.acquire()
			ext, err := cn.GetExtents(ctx, elems[i].Ref, CoordWindow)
			lim.release()
			if err == nil {
				ext.X += elems[i].offX
				ext.Y += elems[i].offY
				elems[i].Ext = ext
			}
		}()
	}
	wg.Wait()
}

// Hygiene drops zero-area and centre-outside rectangles, removes duplicates,
// and sorts top-to-bottom then left-to-right.
func Hygiene(in []Element, winW, winH int32) []Element {
	out := make([]Element, 0, len(in))
	seen := make(map[[4]int32]bool, len(in))
	for _, e := range in {
		if e.Ext.Empty() {
			continue
		}
		cx := e.Ext.X + e.Ext.W/2
		cy := e.Ext.Y + e.Ext.H/2
		if cx < 0 || cx >= winW || cy < 0 || cy >= winH {
			continue
		}
		key := [4]int32{e.Ext.X, e.Ext.Y, e.Ext.W, e.Ext.H}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Ext.Y != out[j].Ext.Y {
			return out[i].Ext.Y < out[j].Ext.Y
		}
		return out[i].Ext.X < out[j].Ext.X
	})
	return out
}
