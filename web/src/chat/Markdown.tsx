import bash from 'highlight.js/lib/languages/bash'
import css from 'highlight.js/lib/languages/css'
import diff from 'highlight.js/lib/languages/diff'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import go from 'highlight.js/lib/languages/go'
import ini from 'highlight.js/lib/languages/ini'
import java from 'highlight.js/lib/languages/java'
import javascript from 'highlight.js/lib/languages/javascript'
import json from 'highlight.js/lib/languages/json'
import markdown from 'highlight.js/lib/languages/markdown'
import python from 'highlight.js/lib/languages/python'
import rust from 'highlight.js/lib/languages/rust'
import sql from 'highlight.js/lib/languages/sql'
import typescript from 'highlight.js/lib/languages/typescript'
import xml from 'highlight.js/lib/languages/xml'
import yaml from 'highlight.js/lib/languages/yaml'
import { useState } from 'react'
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import rehypeHighlight, { type Options as HighlightOptions } from 'rehype-highlight'
import remarkGfm from 'remark-gfm'
import ArtifactViewer from './ArtifactViewer'
import { parseArtifactPath } from './artifactHelpers'

// Only languages common in coding sessions; highlight.js's default set roughly doubles the app's JavaScript.
const highlightOptions: HighlightOptions = {
  detect: false,
  languages: { bash, css, diff, dockerfile, go, ini, java, javascript, json, markdown, python, rust, sql, typescript, xml, yaml },
}

const remarkPlugins = [remarkGfm]
const rehypePlugins: [[typeof rehypeHighlight, HighlightOptions]] = [[rehypeHighlight, highlightOptions]]

// react-markdown strips non-http schemes by default; preserve only .md/.html file:// links for the in-app viewer.
function artifactUrlTransform(url: string): string {
  if (parseArtifactPath(url)) return url
  return defaultUrlTransform(url)
}

function MarkdownContent({
  text,
  onOpenArtifact,
}: {
  text: string
  onOpenArtifact?: (path: string) => void
}) {
  return (
    <div className="markdown">
      <ReactMarkdown
        remarkPlugins={remarkPlugins}
        rehypePlugins={rehypePlugins}
        urlTransform={onOpenArtifact ? artifactUrlTransform : defaultUrlTransform}
        components={{
          a: ({ children, href }) => {
            const artifactPath = onOpenArtifact ? parseArtifactPath(href) : null
            if (artifactPath && onOpenArtifact) {
              return (
                <a
                  href={href}
                  onClick={(event) => {
                    event.preventDefault()
                    onOpenArtifact(artifactPath)
                  }}
                >
                  {children}
                </a>
              )
            }
            return (
              <a href={href} target="_blank" rel="noreferrer noopener">
                {children}
              </a>
            )
          },
          table: ({ children }) => (
            <div className="table-scroll">
              <table>{children}</table>
            </div>
          ),
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
}

export default function Markdown({ text }: { text: string }) {
  const [artifactPath, setArtifactPath] = useState<string | null>(null)
  return (
    <>
      <MarkdownContent text={text} onOpenArtifact={setArtifactPath} />
      {artifactPath && (
        <ArtifactViewer
          path={artifactPath}
          onClose={() => setArtifactPath(null)}
          renderMarkdown={(content) => <MarkdownContent text={content} />}
        />
      )}
    </>
  )
}
