package node

import "github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"

// knowledgeService serves a workspace's notes, project todos and plans, and
// lists the agents' memory files (plan v0.11 package F).
type knowledgeService struct {
	nodev1connect.UnimplementedKnowledgeServiceHandler
	n *Node
}
