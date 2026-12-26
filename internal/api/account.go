package api

import (
	"context"
	"strings"

	"app-professores/internal/mail"
	"app-professores/internal/store"
)

func getMe(r *request) (any, error) {
	me, err := r.q.Me(r.Context())
	if err != nil {
		return nil, err
	}
	workspaces, err := r.q.MyWorkspaces(r.Context())
	if err != nil {
		return nil, err
	}
	invites, err := r.q.MyInvites(r.Context())
	if err != nil {
		return nil, err
	}
	return struct {
		store.MeRow
		Workspaces []store.MyWorkspacesRow `json:"workspaces"`
		Invites    []store.MyInvitesRow    `json:"invites"`
	}{me, workspaces, invites}, nil
}

func renameMe(r *request) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	name, err := text("name", in.Name)
	if err != nil {
		return nil, err
	}
	return r.q.RenameMe(r.Context(), name)
}

func acceptInvite(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	workspace, err := r.q.AcceptInvite(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"workspace_id": workspace}, nil
}

func getWorkspace(r *request) (any, error) { return r.q.GetWorkspace(r.Context()) }

func updateWorkspace(r *request) (any, error) {
	var in store.UpdateWorkspaceParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if r.role != store.MemberRoleAdmin {
		return nil, errForbidden // a RLS também recusa, mas em silêncio
	}
	if in.Name != nil {
		name, err := text("name", *in.Name)
		if err != nil {
			return nil, err
		}
		in.Name = &name
	}
	return r.q.UpdateWorkspace(r.Context(), in)
}

func listMembers(r *request) (any, error) { return r.q.ListMembers(r.Context()) }

func (s *Server) createInvite(r *request) (any, error) {
	var in store.CreateInviteParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	email, err := mail.ParseAddress(strings.ToLower(strings.TrimSpace(in.Email)))
	if err != nil {
		return nil, invalid(err.Error())
	}
	in.Email = email
	workspace, err := r.q.GetWorkspace(r.Context())
	if err != nil {
		return nil, err
	}
	invite, err := r.q.CreateInvite(r.Context(), in)
	if err != nil {
		return nil, err
	}
	// O convite vale mesmo que o e-mail não saia: quem convidou fica a saber.
	out := &struct {
		store.CreateInviteRow
		EmailSent bool `json:"email_sent"`
	}{CreateInviteRow: invite}
	ctx := r.Context()
	r.after = func() error {
		if err := SendInvite(ctx, s.cfg, email, workspace.Name); err != nil {
			s.log.Error("enviar convite", "err", err)
			return nil
		}
		out.EmailSent = true
		return nil
	}
	return created{out}, nil
}

// SendInvite avisa a pessoa. O e-mail não leva token: ela entra com o próprio
// e-mail e aceita o convite já com sessão.
func SendInvite(ctx context.Context, cfg Config, to, workspace string) error {
	return cfg.Mail.Send(ctx, to, "Convite para uma escola",
		"Você foi convidado para "+workspace+".\n\nEntre com este e-mail em "+
			cfg.AppURL+"/entrar e aceite o convite. Vale 14 dias.\n")
}
