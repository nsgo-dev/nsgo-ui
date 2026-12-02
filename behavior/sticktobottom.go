package behavior

import "github.com/nsgo-dev/nsgo/core"

// StickToBottomOptions configures a StickToBottom.
type StickToBottomOptions struct {
	// Threshold is how near the end the viewport counts as at the bottom;
	// 24 points when 0.
	Threshold core.Points
	// Animated scrolls to the end with an animation.
	Animated bool
	// Count and Key are the list's rows, for Unseen: the rows added after
	// the last one seen at the bottom. Key, as core.List's, tells rows
	// added above, which are not unseen, from rows added below; without it
	// every new row counts. A List takes them from the core.List.
	Count func() int
	Key   func(i int) any
	// StartAtTop opens the view at its start instead of its end.
	StartAtTop bool
}

// StickToBottom keeps a scroll view or list at its end while content
// arrives there, as a chat or a log does: it follows new content while the
// viewport is at the bottom, stops following when the user scrolls up and
// counts the rows that arrive meanwhile, and follows again once back at
// the bottom or after ScrollToBottom. Content added above, as older
// messages loading, keeps the visible rows in place in a List with Key.
// Bind the view with List or Scroll.
type StickToBottom struct {
	cx        *core.Scope
	opts      StickToBottomOptions
	ref       *core.Ref
	following *core.Signal[bool]
	atBottom  *core.Signal[bool]
	// seen is the key of the last row seen at the bottom (seenKey) or,
	// without Key, the count then.
	seen    *core.Signal[any]
	last    core.Point
	hasLast bool
}

// NewStickToBottom creates a StickToBottom owned by cx.
func NewStickToBottom(cx *core.Scope, opts StickToBottomOptions) *StickToBottom {
	if opts.Threshold <= 0 {
		opts.Threshold = 24
	}
	s := &StickToBottom{
		cx:        cx,
		opts:      opts,
		following: core.NewSignal(cx, !opts.StartAtTop),
		atBottom:  core.NewSignal(cx, !opts.StartAtTop),
		seen:      core.NewSignalFunc[any](cx, nil, func(a, b any) bool { return a == b }),
	}
	return s
}

// Following reports whether new content scrolls into view. Tracked.
func (s *StickToBottom) Following() bool { return s.following.Get() }

// AtBottom reports whether the viewport is within Threshold of the end.
// Tracked.
func (s *StickToBottom) AtBottom() bool { return s.atBottom.Get() }

// Unseen returns how many rows arrived below since the viewport was last
// at the bottom: what a "3 new messages" button shows. Tracked.
func (s *StickToBottom) Unseen() int {
	if s.opts.Count == nil {
		return 0
	}
	count := s.opts.Count()
	seen := s.seen.Get()
	if seen == nil {
		return 0
	}
	if s.opts.Key == nil {
		n, _ := seen.(int)
		return max(count-n, 0)
	}
	for i := count - 1; i >= 0; i-- {
		if s.opts.Key(i) == seen {
			return count - 1 - i
		}
	}
	return count
}

// markSeen makes the last row the one seen.
func (s *StickToBottom) markSeen() {
	if s.opts.Count == nil {
		return
	}
	s.cx.Untrack(func() {
		count := s.opts.Count()
		switch {
		case s.opts.Key == nil:
			s.seen.Set(count)
		case count > 0:
			s.seen.Set(s.opts.Key(count - 1))
		default:
			s.seen.Set(nil)
		}
	})
}

// ScrollToBottom scrolls to the end and follows new content again.
func (s *StickToBottom) ScrollToBottom() {
	s.following.Set(true)
	s.markSeen()
	if s.ref != nil {
		s.ref.ScrollToEnd(s.opts.Animated)
	}
}

// scrolled follows a scroll event: back at the bottom it follows again;
// moved toward the start away from it, it stops.
func (s *StickToBottom) scrolled(ev core.ScrollEvent, horizontal bool) {
	if ev.Stale {
		return
	}
	at, size, content := ev.Offset.Y, ev.Size.Height, ev.ContentSize.Height
	prev := s.last.Y
	if horizontal {
		at, size, content, prev = ev.Offset.X, ev.Size.Width, ev.ContentSize.Width, s.last.X
	}
	bottom := at+size >= content-s.opts.Threshold
	s.atBottom.Set(bottom)
	switch {
	case bottom:
		s.following.Set(true)
		s.markSeen()
	case s.hasLast && at < prev:
		s.following.Set(false)
	}
	s.last, s.hasLast = ev.Offset, true
}

// start scrolls to the end once the view has its content, and marks what
// shows as seen.
func (s *StickToBottom) start() {
	if s.opts.StartAtTop {
		s.markSeen()
		return
	}
	s.markSeen()
	s.cx.Post(func() {
		if s.ref != nil {
			s.ref.ScrollToEnd(false)
		}
	})
}

// List returns l, a core.List, following its end: its Ref kept or made,
// OnScroll chained, MaintainVisibleContentPosition set to Threshold and
// Count and Key taken for Unseen when the options leave them nil.
func (s *StickToBottom) List(l core.List) core.List {
	if l.Ref == nil {
		l.Ref = new(core.Ref)
	}
	s.ref = l.Ref
	if s.opts.Count == nil {
		s.opts.Count = l.Count
	}
	if s.opts.Key == nil {
		s.opts.Key = l.Key
	}
	l.MaintainVisibleContentPosition = &core.VisibleContentPosition{AutoscrollToBottomThreshold: s.opts.Threshold}
	onScroll := l.OnScroll
	horizontal := l.Horizontal
	l.OnScroll = func(ev core.ScrollEvent) {
		s.scrolled(ev, horizontal)
		if onScroll != nil {
			onScroll(ev)
		}
	}
	if s.opts.Count != nil {
		// Rows arriving while following are seen.
		s.cx.Effect(func() {
			s.opts.Count()
			if core.Untracked(s.cx, s.following.Get) {
				s.markSeen()
			}
		})
	}
	s.start()
	return l
}

// Scroll returns sc, a core.Scroll, following its end: its Ref kept or
// made, OnScroll chained and its children wrapped in a view whose growth
// scrolls to the end while following.
func (s *StickToBottom) Scroll(sc core.Scroll) core.Scroll {
	if sc.Ref == nil {
		sc.Ref = new(core.Ref)
	}
	s.ref = sc.Ref
	onScroll := sc.OnScroll
	horizontal := sc.Horizontal
	sc.OnScroll = func(ev core.ScrollEvent) {
		s.scrolled(ev, horizontal)
		if onScroll != nil {
			onScroll(ev)
		}
	}
	var size core.Size
	content := core.View{
		Style: core.Style{FlexShrink: core.NoShrink},
		OnLayout: func(b core.Bounds) {
			grew := b.Size.Height > size.Height || b.Size.Width > size.Width
			size = b.Size
			if grew && s.following.GetUntracked() {
				s.markSeen()
				s.ref.ScrollToEnd(s.opts.Animated)
			}
		},
		Children: sc.Children,
	}
	if horizontal {
		content.Style.Direction = core.Row
	}
	sc.Children = []core.Node{content}
	s.start()
	return sc
}
