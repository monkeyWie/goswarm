package agentcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/delegation"
	"github.com/monkeyWie/goswarm/internal/provider"
)

type sessionQueueInfo struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type sessionCapabilities struct {
	Send      bool `json:"send"`
	Steer     bool `json:"steer"`
	Queue     bool `json:"queue"`
	Interrupt bool `json:"interrupt"`
}

type sessionStatusResult struct {
	Device         string               `json:"device"`
	Agent          string               `json:"agent"`
	Session        string               `json:"session"`
	Title          string               `json:"title,omitempty"`
	Status         string               `json:"status,omitempty"`
	ActiveTurn     string               `json:"activeTurn,omitempty"`
	LastTurn       string               `json:"lastTurn,omitempty"`
	LastTurnStatus string               `json:"lastTurnStatus,omitempty"`
	WriteAccess    provider.WriteAccess `json:"writeAccess,omitempty"`
	Approvals      int                  `json:"approvals"`
	Queue          *sessionQueueInfo    `json:"queue,omitempty"`
	Model          string               `json:"model,omitempty"`
	Capabilities   sessionCapabilities  `json:"capabilities"`
}

type sessionMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type sessionTurnView struct {
	ID          string                `json:"id"`
	Status      string                `json:"status,omitempty"`
	Messages    []sessionMessage      `json:"messages"`
	Attachments []provider.Attachment `json:"attachments,omitempty"`
}

type sessionReadResult struct {
	Device     string            `json:"device"`
	Agent      string            `json:"agent"`
	Session    string            `json:"session"`
	Status     string            `json:"status,omitempty"`
	ActiveTurn string            `json:"activeTurn,omitempty"`
	Turns      []sessionTurnView `json:"turns"`
}

type sessionWaitResult struct {
	Device      string                `json:"device"`
	Agent       string                `json:"agent"`
	Session     string                `json:"session"`
	Turn        string                `json:"turn,omitempty"`
	State       string                `json:"state"`
	Answer      string                `json:"answer,omitempty"`
	Attachments []provider.Attachment `json:"attachments,omitempty"`
}

type resolvedSession struct {
	device string
	agent  string
	status provider.Status
}

func (s *Server) dispatchSession(ctx context.Context, r request) response {
	cmd, ok := delegation.ParseSession(r.Args)
	if !ok {
		return response{Error: "Invalid session command. See Goswarm agent --help."}
	}
	switch cmd.Action {
	case "create":
		return s.sessionCreate(ctx, cmd, r)
	case "status":
		return s.sessionStatus(ctx, cmd, r)
	case "read":
		return s.sessionRead(ctx, cmd, r)
	case "send":
		return s.sessionSend(ctx, cmd, r)
	case "steer":
		return s.sessionSteer(ctx, cmd, r)
	case "queue":
		return s.sessionQueue(ctx, cmd, r)
	case "interrupt":
		return s.sessionInterrupt(ctx, cmd, r)
	default:
		return response{Error: "Invalid session command. See Goswarm agent --help."}
	}
}

func (s *Server) sessionCreate(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	parent, source := s.parent(ctx, r)
	var parentMode provider.PermissionMode
	needsParent := r.Origin != "" || r.Thread != "" || (cmd.CWD == "" && isParentWorkspaceSelector(cmd.Workspace))
	if needsParent {
		if parent.session == "" {
			return response{Error: "Cannot verify the originating Agent session. No session created. Use --cwd, @device or a registered project ID outside an Agent session."}
		}
		if source.Delegated {
			return response{Error: "A delegated session cannot create another session."}
		}
		var err error
		parentMode, err = s.parentPermission(ctx, parent)
		if err != nil {
			return response{Error: err.Error()}
		}
	}
	destination, ok := s.destinationAgent(ctx, cmd.Device, cmd.Agent, false)
	if !ok {
		return response{Error: "Cannot reach this target. Check its connection and Agent in Goswarm."}
	}
	var options provider.CreateOptions
	if cmd.CWD == "" && !isWorkspaceSelector(cmd.Workspace) {
		var err error
		options, err = s.lookupProject(ctx, cmd.Device, cmd.Agent, destination, cmd.Workspace)
		if err != nil {
			return response{Error: err.Error()}
		}
	}
	opts := delegation.RunOptions{
		Device:    cmd.Device,
		Agent:     cmd.Agent,
		Workspace: cmd.Workspace,
		CWD:       cmd.CWD,
		Model:     cmd.Model,
		Effort:    cmd.Effort,
	}
	return s.startStandalone(ctx, opts, options, r, parent, source, parentMode, false)
}

func (s *Server) connectedDevices() (map[string]bool, []string, error) {
	rows, err := s.hub.List()
	if err != nil {
		return nil, nil, errors.New("Cannot reach connected devices. Check Goswarm.")
	}
	connected := make(map[string]bool, len(rows))
	var order []string
	for _, row := range rows {
		id, _ := row["id"].(string)
		if id != "" && row["connected"] == true && !connected[id] {
			connected[id] = true
			order = append(order, id)
		}
	}
	return connected, order, nil
}

func (s *Server) readySessionAgent(ctx context.Context, deviceID, agentID string) (provider.Status, bool) {
	var agents []provider.Status
	if s.call(ctx, deviceID, control.Request{Method: "providers"}, &agents) != nil {
		return provider.Status{}, false
	}
	for _, a := range agents {
		if a.ID == agentID && a.Enabled && a.Ready() {
			return a, true
		}
	}
	return provider.Status{}, false
}

func (s *Server) confirmSessionExists(ctx context.Context, deviceID, agentID, sessionID string) bool {
	var snap provider.Transcript
	req := control.Request{Method: "transcript", Provider: agentID, Session: sessionID, RecentTurns: 1, HistoryItems: 1}
	if s.call(ctx, deviceID, req, &snap) != nil {
		return false
	}
	return snap.Session.ID == sessionID || len(snap.Turns) > 0
}

func (s *Server) resolveSessionTarget(ctx context.Context, cmd delegation.SessionCommand) (resolvedSession, error) {
	if cmd.Device != "" && cmd.Agent != "" {
		st, ok := s.readySessionAgent(ctx, cmd.Device, cmd.Agent)
		if !ok {
			return resolvedSession{}, errors.New("Cannot reach this device or Agent. Check its connection in Goswarm.")
		}
		return resolvedSession{device: cmd.Device, agent: cmd.Agent, status: st}, nil
	}
	connected, order, err := s.connectedDevices()
	if err != nil {
		return resolvedSession{}, err
	}
	if cmd.Device != "" {
		if !connected[cmd.Device] && cmd.Device != control.LocalTarget {
			return resolvedSession{}, errors.New("Target device is not connected.")
		}
		order = []string{cmd.Device}
		connected = map[string]bool{cmd.Device: true}
	}
	type pair struct{ device, agent string }
	cachedSet := map[pair]bool{}
	var cached []pair
	addCandidate := func(dev, ag string) {
		if dev == "" || ag == "" || (!connected[dev] && dev != control.LocalTarget) {
			return
		}
		if cmd.Device != "" && dev != cmd.Device || cmd.Agent != "" && ag != cmd.Agent {
			return
		}
		p := pair{dev, ag}
		if !cachedSet[p] {
			cachedSet[p] = true
			cached = append(cached, p)
		}
	}
	if s.db != nil {
		if rows, qerr := s.db.QueryContext(ctx, "SELECT DISTINCT env, provider FROM sessions WHERE id=?", cmd.Session); qerr == nil {
			for rows.Next() {
				var dev, ag string
				if rows.Scan(&dev, &ag) == nil {
					addCandidate(dev, ag)
				}
			}
			rows.Close()
		}
		if rows, qerr := s.db.QueryContext(ctx, "SELECT DISTINCT env, agent FROM delegation_tasks WHERE session=?", cmd.Session); qerr == nil {
			for rows.Next() {
				var dev, ag string
				if rows.Scan(&dev, &ag) == nil {
					addCandidate(dev, ag)
				}
			}
			rows.Close()
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	var matches []resolvedSession
	if len(cached) > 0 {
		for _, c := range cached {
			st, ok := s.readySessionAgent(probeCtx, c.device, c.agent)
			if !ok {
				continue
			}
			if s.confirmSessionExists(probeCtx, c.device, c.agent, cmd.Session) {
				matches = append(matches, resolvedSession{device: c.device, agent: c.agent, status: st})
			}
		}
	}
	if len(matches) == 0 {
		var mu sync.Mutex
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4)
		for _, dev := range order {
			var agents []provider.Status
			if s.call(probeCtx, dev, control.Request{Method: "providers"}, &agents) != nil {
				continue
			}
			for _, a := range agents {
				if !a.Enabled || !a.Ready() || (cmd.Agent != "" && a.ID != cmd.Agent) {
					continue
				}
				dev, a := dev, a
				select {
				case <-probeCtx.Done():
					break
				case slots <- struct{}{}:
					wg.Go(func() {
						defer func() { <-slots }()
						found := false
						var page provider.SessionPage
						if s.call(probeCtx, dev, control.Request{Method: "sessions", Provider: a.ID}, &page) == nil {
							for _, ss := range page.Sessions {
								if ss.ID == cmd.Session {
									found = true
									break
								}
							}
						}
						if !found && a.Capabilities.History {
							found = s.confirmSessionExists(probeCtx, dev, a.ID, cmd.Session)
						}
						if found {
							mu.Lock()
							matches = append(matches, resolvedSession{device: dev, agent: a.ID, status: a})
							mu.Unlock()
						}
					})
				}
			}
		}
		wg.Wait()
	}
	if len(matches) == 0 {
		return resolvedSession{}, errors.New("Session not found on any connected device. Specify --device DEVICE --agent AGENT if needed.")
	}
	if len(matches) > 1 {
		labels := make([]string, len(matches))
		for i, m := range matches {
			labels[i] = m.device + "/" + m.agent
		}
		sort.Strings(labels)
		return resolvedSession{}, fmt.Errorf("Multiple sessions match this ID (%s). Specify --device DEVICE --agent AGENT.", strings.Join(labels, ", "))
	}
	return matches[0], nil
}

func (s *Server) verifySessionCaller(ctx context.Context, r request, target resolvedSession, sessionID string, write bool) (provider.PermissionMode, error) {
	if r.Origin == "" && r.Thread == "" {
		return "", nil
	}
	parent, source := s.parent(ctx, r)
	if parent.session == "" {
		return "", errors.New("Cannot verify the originating Agent session.")
	}
	if source.Delegated {
		return "", errors.New("A delegated session cannot control another session.")
	}
	if target.device == control.LocalTarget && target.agent == parent.agent && sessionID == parent.session {
		return "", errors.New("A session cannot control itself.")
	}
	if !write {
		return "", nil
	}
	parentMode, err := s.parentPermission(ctx, parent)
	if err != nil {
		return "", err
	}
	if target.status.Capabilities.ComposerSettings {
		targetCtrl, ok := s.permissionControl(ctx, target.device, target.agent, sessionID)
		if !ok || !slices.Contains(permissionCandidates(parentMode), targetCtrl.SelectedPermission) {
			return "", errors.New("Target session permissions exceed the originating session's permissions. No input sent.")
		}
		return targetCtrl.SelectedPermission, nil
	}
	return parentMode, nil
}

func activeTurnID(snapshot provider.Transcript) string {
	if snapshot.Session.Status == "interrupted" && snapshot.Session.ActiveTurnID == "" {
		return ""
	}
	if snapshot.Session.ActiveTurnID != "" {
		return snapshot.Session.ActiveTurnID
	}
	if len(snapshot.Turns) > 0 {
		last := snapshot.Turns[len(snapshot.Turns)-1]
		if active(last.Status) {
			return last.ID
		}
	}
	return ""
}

func (s *Server) readSessionApprovals(ctx context.Context, target resolvedSession, sessionID string) []provider.Approval {
	var approvals []provider.Approval
	_ = s.call(ctx, target.device, control.Request{Method: "approvals", Provider: target.agent, Session: sessionID}, &approvals)
	return approvals
}

func (s *Server) sessionStatus(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, false); err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 1, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session. Check the connection and session ID."}
	}
	approvals := s.readSessionApprovals(ctx, target, cmd.Session)
	out := sessionStatusResult{
		Device:      target.device,
		Agent:       target.agent,
		Session:     cmd.Session,
		Title:       snapshot.Session.Title,
		Status:      snapshot.Session.Status,
		ActiveTurn:  activeTurnID(snapshot),
		WriteAccess: snapshot.Session.WriteAccess,
		Approvals:   len(approvals),
		Model:       snapshot.Session.Model,
		Capabilities: sessionCapabilities{
			Send:      target.status.Capabilities.Send,
			Steer:     target.status.Capabilities.Steer,
			Queue:     target.status.Capabilities.QueueInput,
			Interrupt: target.status.Capabilities.Interrupt,
		},
	}
	if len(snapshot.Turns) > 0 {
		last := snapshot.Turns[len(snapshot.Turns)-1]
		out.LastTurn = last.ID
		out.LastTurnStatus = last.Status
	}
	if snapshot.Queue != nil {
		out.Queue = &sessionQueueInfo{State: snapshot.Queue.State, Count: len(snapshot.Queue.Messages)}
	}
	return response{Result: out}
}

func projectTurnMessages(turn provider.Turn) []sessionMessage {
	messages := []sessionMessage{}
	for _, item := range turn.Items {
		switch item.Role {
		case "user":
			if text := strings.TrimSpace(item.Text); text != "" {
				messages = append(messages, sessionMessage{Role: "user", Text: item.Text})
			}
		case "assistant":
			if (item.Type == "" || item.Type == "agentMessage") && strings.TrimSpace(item.Text) != "" {
				messages = append(messages, sessionMessage{Role: "assistant", Text: item.Text})
			}
		}
	}
	return messages
}

func (s *Server) sessionRead(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, false); err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: cmd.Turns, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session transcript. Check the connection and session ID."}
	}
	turns := make([]sessionTurnView, 0, len(snapshot.Turns))
	for _, t := range snapshot.Turns {
		turns = append(turns, sessionTurnView{
			ID:          t.ID,
			Status:      t.Status,
			Messages:    projectTurnMessages(t),
			Attachments: taskOutputs(t),
		})
	}
	return response{Result: sessionReadResult{
		Device:     target.device,
		Agent:      target.agent,
		Session:    cmd.Session,
		Status:     snapshot.Session.Status,
		ActiveTurn: activeTurnID(snapshot),
		Turns:      turns,
	}}
}

func (s *Server) sessionSend(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if !target.status.Capabilities.Send {
		return response{Error: "Target Agent does not support sending messages."}
	}
	targetPerm, err := s.verifySessionCaller(ctx, r, target, cmd.Session, true)
	if err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 1, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session state. No message sent."}
	}
	if snapshot.Session.WriteAccess == provider.WriteReadOnly {
		return response{Error: "Target session is read-only. No message sent."}
	}
	if len(s.readSessionApprovals(ctx, target, cmd.Session)) > 0 {
		return response{Error: "Target session is waiting for approval in Goswarm. No message sent."}
	}
	if activeTurnID(snapshot) != "" {
		return response{Error: "Target session is currently running. Use session steer or session queue instead."}
	}
	if q := snapshot.Queue; q != nil && (len(q.Messages) > 0 || (q.State != "" && q.State != "ready")) {
		return response{Error: "Target session has queued messages. Check Goswarm before sending."}
	}
	var lastTurn string
	if len(snapshot.Turns) > 0 {
		lastTurn = snapshot.Turns[len(snapshot.Turns)-1].ID
	}
	result := sessionResult{Device: target.device, Agent: target.agent, Session: cmd.Session, State: "submitted", PreviousTurn: lastTurn}
	ref := task{target: target.device, agent: target.agent, session: cmd.Session}
	var model string
	if cmd.Model != "" {
		models, err := s.models(ctx, target.device, target.agent, "", cmd.Session)
		if err != nil {
			return response{Error: err.Error()}
		}
		model, err = resolveModel(models, cmd.Model)
		if err != nil {
			return response{Error: err.Error()}
		}
		result.Model = model
	}
	if cmd.Effort != "" {
		result.RequestedEffort = cmd.Effort
		observed, err := s.applyEffort(ctx, ref, model, cmd.Effort, targetPerm)
		if err != nil {
			return response{Error: err.Error()}
		}
		if result.Model == "" && observed.Model != "" {
			result.Model = observed.Model
		}
		result.Effort = observed.Effort
		result.EffortFallback = !sameEffort(cmd.Effort, result.Effort)
	}
	if err := s.call(ctx, target.device, control.Request{Method: "send", Provider: target.agent, Session: cmd.Session, Text: r.Prompt, Model: result.Model}, nil); err != nil {
		result.State = "unconfirmed"
		return response{Result: result, Error: "Message submission not confirmed. Check session status. Do not resend."}
	}
	return response{Result: result}
}

func (s *Server) sessionSteer(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if !target.status.Capabilities.Steer {
		return response{Error: "Target Agent does not support mid-turn steering."}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, true); err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 1, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session state. No steer sent."}
	}
	if snapshot.Session.WriteAccess == provider.WriteReadOnly {
		return response{Error: "Target session is read-only. No steer sent."}
	}
	if len(s.readSessionApprovals(ctx, target, cmd.Session)) > 0 {
		return response{Error: "Target session is waiting for approval in Goswarm. No steer sent."}
	}
	turn := activeTurnID(snapshot)
	if turn == "" {
		return response{Error: "Target session has no active turn. Use session send instead."}
	}
	if cmd.Turn != "" && cmd.Turn != turn {
		return response{Error: "Target active turn changed. Check session status before steering."}
	}
	result := sessionResult{Device: target.device, Agent: target.agent, Session: cmd.Session, Turn: turn, State: "steered"}
	if err := s.call(ctx, target.device, control.Request{Method: "steer", Strict: true, Provider: target.agent, Session: cmd.Session, Turn: turn, Text: r.Prompt}, nil); err != nil {
		result.State = "unconfirmed"
		return response{Result: result, Error: "Steer not confirmed. Check session status before taking further action."}
	}
	return response{Result: result}
}

func (s *Server) sessionQueue(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if !target.status.Capabilities.QueueInput {
		return response{Error: "Target Agent does not support message queueing."}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, true); err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 1, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session state. Nothing queued."}
	}
	if snapshot.Session.WriteAccess == provider.WriteReadOnly {
		return response{Error: "Target session is read-only. Nothing queued."}
	}
	if len(s.readSessionApprovals(ctx, target, cmd.Session)) > 0 {
		return response{Error: "Target session is waiting for approval in Goswarm. Nothing queued."}
	}
	turn := activeTurnID(snapshot)
	if turn == "" {
		return response{Error: "Target session has no active turn. Use session send instead."}
	}
	if cmd.Turn != "" && cmd.Turn != turn {
		return response{Error: "Target active turn changed. Check session status before queueing."}
	}
	result := sessionResult{Device: target.device, Agent: target.agent, Session: cmd.Session, Turn: turn, State: "queued"}
	if err := s.call(ctx, target.device, control.Request{Method: "queue.add", Provider: target.agent, Session: cmd.Session, Turn: turn, Text: r.Prompt}, nil); err != nil {
		result.State = "unconfirmed"
		return response{Result: result, Error: "Queue submission not confirmed. Check session status before taking further action."}
	}
	return response{Result: result}
}

func (s *Server) sessionInterrupt(ctx context.Context, cmd delegation.SessionCommand, r request) response {
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if !target.status.Capabilities.Interrupt {
		return response{Error: "Target Agent does not support interruption."}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, true); err != nil {
		return response{Error: err.Error()}
	}
	var snapshot provider.Transcript
	if err := s.call(ctx, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 1, HistoryItems: 100}, &snapshot); err != nil {
		return response{Error: "Cannot read target session state. Interrupt not sent."}
	}
	if snapshot.Session.WriteAccess == provider.WriteReadOnly {
		return response{Error: "Target session is read-only. Interrupt not sent."}
	}
	turn := activeTurnID(snapshot)
	if turn == "" {
		return response{Error: "Target session has no active turn to interrupt."}
	}
	if cmd.Turn != "" && cmd.Turn != turn {
		return response{Error: "Target active turn changed. Check session status before interrupting."}
	}
	result := sessionResult{Device: target.device, Agent: target.agent, Session: cmd.Session, Turn: turn, State: "stopping"}
	if err := s.call(ctx, target.device, control.Request{Method: "interrupt", Provider: target.agent, Session: cmd.Session, Turn: turn}, nil); err != nil {
		return response{Error: "Stop not confirmed. Check the session in Goswarm."}
	}
	return response{Result: result}
}

func (s *Server) sessionWait(ctx context.Context, r request) response {
	cmd, ok := delegation.ParseSession(r.Args)
	if !ok || cmd.Action != "wait" {
		return response{Error: "Invalid session wait command."}
	}
	target, err := s.resolveSessionTarget(ctx, cmd)
	if err != nil {
		return response{Error: err.Error()}
	}
	if _, err := s.verifySessionCaller(ctx, r, target, cmd.Session, false); err != nil {
		return response{Error: err.Error()}
	}
	watchTurn := cmd.Turn
	afterTurn := cmd.After
	var final response
	done := false
	s.follow(ctx, target.device, target.agent, cmd.Session, func(read context.Context, terminal bool) (bool, bool) {
		var snapshot provider.Transcript
		if err := s.call(read, target.device, control.Request{Method: "transcript", Provider: target.agent, Session: cmd.Session, RecentTurns: 2, HistoryItems: 100}, &snapshot); err != nil {
			return false, true
		}
		var turn *provider.Turn
		if watchTurn != "" {
			for i := range snapshot.Turns {
				if snapshot.Turns[i].ID == watchTurn {
					turn = &snapshot.Turns[i]
					break
				}
			}
			if turn == nil {
				// If a brand-new turn hasn't materialized yet, keep waiting.
				return false, false
			}
		} else if afterTurn != "" {
			if len(snapshot.Turns) == 0 {
				return false, false
			}
			last := &snapshot.Turns[len(snapshot.Turns)-1]
			if last.ID == "" || last.ID == afterTurn {
				return false, false
			}
			turn = last
			watchTurn = last.ID
		} else if len(snapshot.Turns) > 0 {
			last := &snapshot.Turns[len(snapshot.Turns)-1]
			turn = last
			if active(last.Status) {
				watchTurn = last.ID
			}
		} else {
			return false, false
		}
		state := turn.Status
		if active(state) && snapshot.Session.Status == "interrupted" && snapshot.Session.ActiveTurnID == "" {
			state = "interrupted"
		}
		if terminal && active(state) {
			return false, true
		}
		if active(state) {
			if len(s.readSessionApprovals(read, target, cmd.Session)) > 0 {
				final = response{Result: sessionWaitResult{
					Device:  target.device,
					Agent:   target.agent,
					Session: cmd.Session,
					Turn:    turn.ID,
					State:   "needsApproval",
				}}
				done = true
				return true, false
			}
			return false, false
		}
		out := sessionWaitResult{
			Device:  target.device,
			Agent:   target.agent,
			Session: cmd.Session,
			Turn:    turn.ID,
			State:   state,
		}
		if state == "completed" {
			out.Attachments = taskOutputs(*turn)
			for _, item := range turn.Items {
				if (item.Role == "assistant") && (item.Type == "" || item.Type == "agentMessage") && item.Text != "" {
					out.Answer = item.Text
				}
			}
		}
		final = response{Result: out}
		done = true
		return true, false
	}, func() {})
	if done {
		return final
	}
	return response{Error: "Wait cancelled."}
}
