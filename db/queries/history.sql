-- name: ListHistory :many
-- Do mais recente para o mais antigo, antes de before (0 = do princípio).
-- Sem nome = a conta foi excluída.
select h.id, h.at, h.action, h.actor_id, h.target_id, a.name as actor, t.name as target, p.name as previous,
       h.class_name, h.subject, h.from_role, h.to_role
  from history h
  left join users a on a.id = h.actor_id
  left join users t on t.id = h.target_id
  left join users p on p.id = h.previous_id
 where h.workspace_id = cur_ws() and (@before::bigint = 0 or h.id < @before) and h.at >= now() - interval '1 year'
 order by h.id desc limit 21;
