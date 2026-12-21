package schedule

import (
	"os"
	"path/filepath"
)

// SkillName is the folder the skill is installed in, under ~/.claude/skills.
const SkillName = "ducorin-schedule"

// Skill teaches a coding agent to write .ducorin/schedules.json, which Ducorin then shows for approval.
const Skill = `---
name: ducorin-schedule
description: Create or change a Ducorin schedule that runs a coding agent on a timetable (every morning, every hour, every Monday...). Use when the user asks to schedule, repeat or automate a prompt with Ducorin.
---

# Ducorin schedules

Ducorin runs a coding agent in a project on a timetable. Schedules live in the project, in
` + "`.ducorin/schedules.json`" + `. Ducorin reads the file and lists each schedule in the project's
Schedules screen. **A new or changed schedule does not run until the user approves it in Ducorin.**

## File format

` + "```json" + `
{
  "schedules": [
    {
      "name": "Morning AI news",
      "description": "Short summary of yesterday's AI news",
      "cron": "0 8 * * *",
      "agent": "claude",
      "model": "",
      "mode": "",
      "prompt": "Give me a short summary of the most important AI news from the last 24 hours.",
      "newChatEachRun": false
    }
  ]
}
` + "```" + `

- ` + "`name`" + ` (required): unique in this file, under 80 characters. Ducorin matches schedules by name.
- ` + "`cron`" + ` (required): five fields, minute hour day-of-month month day-of-week, in the computer's time zone.
  - Every day at 8:00: ` + "`0 8 * * *`" + `
  - Every hour: ` + "`0 * * * *`" + `
  - Every 15 minutes: ` + "`*/15 * * * *`" + `
  - Weekdays at 9:30: ` + "`30 9 * * 1-5`" + `
  - Every Monday at 7:00: ` + "`0 7 * * 1`" + `
  - First day of each month at 6:00: ` + "`0 6 1 * *`" + `
- ` + "`prompt`" + ` (required): exactly what the agent is asked each run. Write it so it works without
  anyone answering questions, since nobody may be watching.
- ` + "`agent`" + `: claude, codex, gemini, antigravity... Leave empty for Ducorin's default agent.
- ` + "`model`" + `, ` + "`mode`" + `: leave empty for the agent's defaults unless the user asked.
- ` + "`newChatEachRun`" + `: false (default) keeps every run in one chat, so the agent can compare with
  earlier runs ("since yesterday..."). true starts a fresh chat each time.

## Steps

1. Read ` + "`.ducorin/schedules.json`" + ` if it exists, and keep every other schedule in it unchanged.
2. Add or edit the one schedule the user asked for. Ask about the time and time zone if unclear.
3. Write valid JSON (two-space indent).
4. Tell the user: "Open this project in Ducorin, tap ⋯ → Schedules, and approve **<name>**. It runs
   only after you approve it, and again needs approval whenever the file changes."
`

// SkillPath is where the skill file goes for Claude Code.
func SkillPath(home string) string {
	return filepath.Join(home, ".claude", "skills", SkillName, "SKILL.md")
}

// InstallSkill writes the skill for Claude Code, replacing an older copy.
func InstallSkill(home string) (string, error) {
	path := SkillPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(Skill), 0o644)
}

// SkillInstalled reports whether Claude Code has the current skill.
func SkillInstalled(home string) bool {
	data, err := os.ReadFile(SkillPath(home))
	return err == nil && string(data) == Skill
}
