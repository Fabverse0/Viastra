package main

import "testing"

func TestMCPPendingProposalRemainsDecidableAfterRevocation(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	id, secret := a.aiToken(session, aiAccess{mayPropose: true})
	proposed := a.data(secret, "usul_tugas", map[string]any{"title": "Review the plan"})
	proposalID := proposed["proposal_id"].(string)
	a.call("POST", "/api/ai/tokens/"+id+"/revoke", session, "", 204)
	pending := a.proposals(session, "pending")
	if len(pending) != 1 || pending[0]["id"] != proposalID {
		t.Fatal("revocation removed the pending proposal from the owner's queue")
	}
	if got := a.call("POST", "/api/ai/proposals/"+proposalID+"/accept", session, "", 200); got["status"] != "accepted" {
		t.Fatalf("proposal status = %v, want accepted", got["status"])
	}
}
