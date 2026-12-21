package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/tray"
)

var (
	plainIcon = plainTrayIcon()
	badgeIcon = badgeTrayIcon()
)

// iconKind names an icon: "plain", "badge", or "other".
func iconKind(ic tray.Icon) string {
	same := func(a, b tray.Icon) bool {
		return bytes.Equal(a.PNG, b.PNG) && bytes.Equal(a.ARGB32, b.ARGB32)
	}
	switch {
	case same(ic, plainIcon):
		return "plain"
	case same(ic, badgeIcon):
		return "badge"
	default:
		return "other"
	}
}

func iconKinds(ft *fakeTray) string {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	var out []string
	for _, ic := range ft.icons {
		out = append(out, iconKind(ic))
	}
	return strings.Join(out, ",")
}

func TestBadgeIconIsTheMarkWithADot(t *testing.T) {
	if badgeIcon.Size != plainIcon.Size || len(badgeIcon.ARGB32) != badgeIcon.Size*badgeIcon.Size*4 {
		t.Fatalf("badge icon forms: size %d, ARGB32 %d bytes", badgeIcon.Size, len(badgeIcon.ARGB32))
	}
	if bytes.Equal(badgeIcon.PNG, plainIcon.PNG) || bytes.Equal(badgeIcon.ARGB32, plainIcon.ARGB32) {
		t.Error("the badge icon should differ from the plain one in every form")
	}
	if len(plainIcon.PNG) == 0 || len(plainIcon.ARGB32) != plainIcon.Size*plainIcon.Size*4 {
		t.Errorf("plain icon forms: %d, %d bytes", len(plainIcon.PNG), len(plainIcon.ARGB32))
	}
}

func menuShape(ft *fakeTray) (ids, headers string) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	var i, h []string
	for _, it := range ft.menu {
		switch {
		case it.Kind == tray.KindHeader:
			h = append(h, it.Title)
		case !it.Separator:
			i = append(i, it.ID)
		}
	}
	return strings.Join(i, ","), strings.Join(h, ",")
}
