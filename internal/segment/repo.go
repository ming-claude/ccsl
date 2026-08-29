package segment

// RepoSegment displays the origin remote's identity. Claude Code parses it
// out of the remote for us, so this costs no subprocess.
type RepoSegment struct{}

func (s *RepoSegment) Name() string { return "repo" }

func (s *RepoSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil || ctx.Stdin.Workspace == nil || ctx.Stdin.Workspace.Repo == nil {
		return nil
	}
	repo := ctx.Stdin.Workspace.Repo
	if repo.Owner == "" || repo.Name == "" {
		return nil
	}
	text := repo.Owner + "/" + repo.Name
	// The host only earns its width when it is not the assumed one.
	if repo.Host != "" && repo.Host != "github.com" {
		text = repo.Host + "/" + text
	}
	return &SegmentOutput{Primary: text, IsVariable: true, MinWidth: 8}
}
