import { ChevronLeft, FolderOpen } from 'lucide-react'
import { useState } from 'react'
import { useLocation } from 'wouter'
import { apiPost, useApi } from '../api'
import '../chat/chat.css'
import Composer from '../chat/Composer'
import { loadNewChatSettings, saveNewChatSettings } from '../chat/runSettings'
import IconLink from '../components/IconLink'
import type { OutgoingMessage, Project, RunSettings } from '../types'

export default function NewChat({ projectId }: { projectId: string }) {
  const projectPath = `/p/${encodeURIComponent(projectId)}`
  const projects = useApi<Project[]>('/api/projects')
  const project = projects.data?.find((each) => each.id === projectId)
  const [settings, setSettings] = useState(loadNewChatSettings)
  const [, navigate] = useLocation()

  const submit = async (message: OutgoingMessage) => {
    const created = await apiPost<{ sessionId: string }>(`/api/projects/${encodeURIComponent(projectId)}/sessions`, { ...message, settings })
    navigate(`${projectPath}/s/${encodeURIComponent(created.sessionId)}`, { replace: true })
  }

  const changeSettings = async (next: RunSettings) => {
    setSettings(next)
    saveNewChatSettings(next)
  }

  return (
    <main className="page chat-page">
      <header className="chat-header">
        <IconLink href={projectPath} label="Sessions">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <IconLink href="/" label="Projects">
          <FolderOpen size={18} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <div className="chat-title truncate">New chat</div>
      </header>
      <section className="new-chat-intro">
        <h1>{project?.name ?? 'New chat'}</h1>
        {project?.path && <p className="hint truncate">{project.path}</p>}
        <p className="hint">Claude runs on your computer in this folder. Choose the mode and model below, then send the first message.</p>
      </section>
      <footer className="chat-footer">
        <Composer
          projectId={projectId}
          draftKey={`tether.draft.${projectId}/new`}
          settings={settings}
          status={undefined}
          notes={[]}
          blocked={false}
          onSettingsChange={changeSettings}
          submit={submit}
          onNewChat={() => {}}
        />
      </footer>
    </main>
  )
}
