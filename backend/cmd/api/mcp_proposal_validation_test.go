package main

import "testing"

func TestMCPProposalUsesVisibleTitleAndBoundedBlankLines(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	_, secret := a.aiToken(session, aiAccess{mayPropose: true})
	for _, title := range []string{"\u200c\u200d", "\ufe0f", "\u034f"} {
		if got := a.tool(secret, "usul_catatan", map[string]any{"title": title}); !got.refused {
			t.Errorf("invisible title %q was accepted", title)
		}
	}
	if got := a.tool(secret, "usul_catatan", map[string]any{"title": "Notes", "body": "one\n \n\t\n\n two"}); !got.refused {
		t.Error("more than two consecutive blank lines were accepted")
	}
	for _, title := range []string{"👩\u200d💻", "می\u200cروم"} {
		if got := a.tool(secret, "usul_catatan", map[string]any{"title": title, "body": "one\n\n\ntwo"}); got.refused {
			t.Errorf("title with a joiner was refused: %s", got.text)
		}
	}
}
