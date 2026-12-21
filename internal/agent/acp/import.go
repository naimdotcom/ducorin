package acp

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/agent/shared"
)

const (
	listLifetime = time.Minute
	maxListPages = 20
	// A chat Ducorin saved this recently after the agent's last change is not behind.
	behindMargin = time.Minute
)

var _ agent.Importer = (*Agent)(nil)

// ownChats is every chat the program keeps, in whatever folder.
func (driver *Agent) ownChats(folder string) ([]agent.OutsideChat, error) {
	if !driver.manifest.Features.Resume {
		return nil, nil
	}
	driver.listMutex.Lock()
	defer driver.listMutex.Unlock()
	if time.Since(driver.listedAt) < listLifetime {
		return driver.listed, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	running, err := driver.start(ctx, folder, &probe{commands: make(chan []agent.Command, 1)}, nil)
	if err != nil {
		return nil, err
	}
	defer running.kill()
	var chats []agent.OutsideChat
	capable := running.info.AgentCapabilities.SessionCapabilities.List != nil && running.info.AgentCapabilities.LoadSession
	params := map[string]string{}
	for page := 0; capable && page < maxListPages; page++ {
		var result listResult
		if err := running.conn.call(ctx, "session/list", params, &result); err != nil {
			return nil, err
		}
		for _, each := range result.Sessions {
			// Looking up models makes a session with nothing in it, which has no title.
			if strings.TrimSpace(each.Title) == "" {
				continue
			}
			updated, _ := time.Parse(time.RFC3339, each.UpdatedAt)
			chats = append(chats, agent.OutsideChat{Agent: driver.manifest.ID, ID: each.SessionID, Title: each.Title, Folder: each.Cwd, UpdatedAt: updated})
		}
		if result.NextCursor == "" {
			break
		}
		params = map[string]string{"cursor": result.NextCursor}
	}
	driver.listed, driver.listedAt = chats, time.Now()
	return chats, nil
}

func sameFolder(a, b string) bool {
	realA, errA := filepath.EvalSymlinks(a)
	realB, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && realA == realB
}

// OutsideChats are the project's chats that Ducorin has no copy of, or an older one.
func (driver *Agent) OutsideChats(project string) ([]agent.OutsideChat, error) {
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return nil, err
	}
	all, err := driver.ownChats(folder)
	if err != nil {
		return nil, err
	}
	saved := driver.host.Library.AgentChats(project)
	var outside []agent.OutsideChat
	for _, chat := range all {
		if !sameFolder(chat.Folder, folder) {
			continue
		}
		if session, ok := saved[driver.manifest.ID+"/"+chat.ID]; ok {
			path, err := driver.host.Library.SessionPath(project, session)
			if err != nil {
				continue
			}
			driver.adoptTitle(project, session, path, chat.Title)
			info, err := os.Stat(path)
			if err != nil || !chat.UpdatedAt.After(info.ModTime().Add(behindMargin)) {
				continue
			}
			chat.Session = session
		}
		outside = append(outside, chat)
	}
	return outside, nil
}

// adoptTitle gives a saved chat the title the agent lists for it; chats saved before Ducorin kept titles show their first prompt.
func (driver *Agent) adoptTitle(project, session, path, title string) {
	if live := driver.live(project + "/" + session); live != nil {
		live.mutex.Lock()
		live.recordTitle(title)
		live.mutex.Unlock()
		return
	}
	title = strings.TrimSpace(title)
	if title == "" || title == driver.host.Library.SessionAITitle(project, session) {
		return
	}
	folder, _ := driver.host.ProjectFolder(project)
	shared.Transcript{Path: path, Cwd: folder, Agent: driver.manifest.Name}.Append(map[string]any{"type": "ai-title", "aiTitle": title})
}

// Import copies one of the program's chats into a Ducorin transcript and returns its session ID.
func (driver *Agent) Import(project, agentSession string) (string, error) {
	folder, err := driver.host.ProjectFolder(project)
	if err != nil {
		return "", err
	}
	// Only a chat the program itself lists for this folder is loaded, whatever the phone sent.
	all, err := driver.ownChats(folder)
	if err != nil {
		return "", err
	}
	var found *agent.OutsideChat
	for index, chat := range all {
		if chat.ID == agentSession && sameFolder(chat.Folder, folder) {
			found = &all[index]
		}
	}
	if found == nil {
		return "", errNotOnChat
	}

	driver.importMutex.Lock()
	defer driver.importMutex.Unlock()
	id, ok := driver.host.Library.AgentChats(project)[driver.manifest.ID+"/"+agentSession]
	if !ok {
		id = sessionName(agentSession)
	}
	if open := driver.live(project + "/" + id); open != nil {
		if open.isWorking() {
			return "", errBusy
		}
		driver.mutex.Lock()
		delete(driver.sessions, open.key())
		driver.mutex.Unlock()
		open.close()
		driver.host.Attention.SetDucorinProcess(project, id, false)
	}
	directory := filepath.Join(driver.host.ChatsRoot, project)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(directory, id+".jsonl")
	partial := path + ".import"
	os.Remove(partial)
	defer os.Remove(partial)

	chat := driver.newSession(project, folder)
	chat.importing = true
	chat.chat = shared.Transcript{Path: partial, Cwd: folder, Agent: driver.manifest.Name}
	chat.chat.Append(map[string]any{"type": "agent-session", "agent": driver.manifest.ID, "agentSession": agentSession, "imported": true})
	chat.chat.Append(map[string]any{"type": "ai-title", "aiTitle": found.Title})
	if err := chat.open(agentSession); err != nil {
		return "", err
	}
	chat.mutex.Lock()
	chat.flush()
	chat.finishOpenTools()
	chat.mutex.Unlock()
	chat.close()

	if err := os.Rename(partial, path); err != nil {
		return "", err
	}
	if !found.UpdatedAt.IsZero() {
		// The chat list sorts by file time, and a later change outside is found by comparing with it.
		if err := os.Chtimes(path, time.Now(), found.UpdatedAt); err != nil {
			log.Printf("date imported chat: %v", err)
		}
	}
	return id, nil
}
