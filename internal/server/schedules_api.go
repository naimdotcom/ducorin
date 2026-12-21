package server

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"ducorin/internal/schedule"
	"ducorin/internal/store"
)

const maxScheduleBodyBytes = 64 << 10

type schedulesAPI struct {
	store     *store.Store
	scheduler *schedule.Scheduler
}

func (api *schedulesAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{project}/schedules", api.handleList)
	mux.HandleFunc("POST /api/projects/{project}/schedules", api.handleAdd)
	mux.HandleFunc("PUT /api/schedules/{id}", api.handleUpdate)
	mux.HandleFunc("DELETE /api/schedules/{id}", api.handleDelete)
	mux.HandleFunc("POST /api/schedules/{id}/approve", api.handleApprove)
	mux.HandleFunc("POST /api/schedules/{id}/run", api.handleRun)
	mux.HandleFunc("GET /api/schedules/skill", api.handleSkillStatus)
	mux.HandleFunc("POST /api/schedules/skill", api.handleInstallSkill)
}

// scheduleView is a schedule with when it runs next, worked out from its timetable.
type scheduleView struct {
	store.Schedule
	NextRunAt time.Time `json:"nextRunAt,omitzero"`
}

type schedulesResponse struct {
	Schedules []scheduleView `json:"schedules"`
	// FilePath is where an agent writes schedules in the project, for the screen's explanation.
	FilePath string `json:"filePath"`
	// FileProblem is why the project's schedules file couldn't be read, such as invalid JSON.
	FileProblem string `json:"fileProblem,omitempty"`
}

// scheduleInput is what the app's form sends; file schedules only take Enabled.
type scheduleInput struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Cron           string `json:"cron"`
	Agent          string `json:"agent"`
	Model          string `json:"model"`
	Mode           string `json:"mode"`
	Prompt         string `json:"prompt"`
	NewChatEachRun bool   `json:"newChatEachRun"`
	Enabled        *bool  `json:"enabled"`
}

const fileScheduleMessage = "This schedule comes from " + schedule.FilePath + " in the project. Change or remove it in that file."

func view(saved store.Schedule) scheduleView {
	next, _ := schedule.NextRun(saved.Cron, time.Now())
	if !saved.Enabled || !saved.Approved {
		next = time.Time{}
	}
	return scheduleView{Schedule: saved, NextRunAt: next}
}

func (api *schedulesAPI) handleList(writer http.ResponseWriter, request *http.Request) {
	project := request.PathValue("project")
	response := schedulesResponse{Schedules: []scheduleView{}, FilePath: schedule.FilePath}
	if err := api.scheduler.SyncFile(project); err != nil {
		response.FileProblem = err.Error()
	}
	saved, err := api.store.Schedules(project)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	for _, each := range saved {
		response.Schedules = append(response.Schedules, view(each))
	}
	writeJSON(writer, request, response)
}

func (api *schedulesAPI) handleAdd(writer http.ResponseWriter, request *http.Request) {
	var input scheduleInput
	if !readJSON(writer, request, &input, maxScheduleBodyBytes) {
		return
	}
	saved := store.Schedule{
		Project: request.PathValue("project"), Name: input.Name, Description: input.Description, Cron: input.Cron,
		Agent: input.Agent, Model: input.Model, Mode: input.Mode, Prompt: input.Prompt,
		NewChatEachRun: input.NewChatEachRun, Source: store.ScheduleFromApp, Approved: true, Enabled: true,
		CreatedAt: time.Now(),
	}
	if err := schedule.Check(saved); err != nil {
		writeMessage(writer, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := api.store.AddSchedule(saved)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, view(saved))
}

// found reads the schedule in the path, writing the error itself when there is none.
func (api *schedulesAPI) found(writer http.ResponseWriter, request *http.Request) (store.Schedule, bool) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil {
		writeMessage(writer, http.StatusNotFound, "This schedule no longer exists.")
		return store.Schedule{}, false
	}
	saved, err := api.store.Schedule(id)
	if errors.Is(err, store.ErrNoSchedule) {
		writeMessage(writer, http.StatusNotFound, "This schedule no longer exists.")
		return store.Schedule{}, false
	}
	if err != nil {
		writeAPIError(writer, err)
		return store.Schedule{}, false
	}
	return saved, true
}

func (api *schedulesAPI) handleUpdate(writer http.ResponseWriter, request *http.Request) {
	saved, ok := api.found(writer, request)
	if !ok {
		return
	}
	var input scheduleInput
	if !readJSON(writer, request, &input, maxScheduleBodyBytes) {
		return
	}
	if saved.Source == store.ScheduleFromFile {
		if input.Enabled == nil {
			writeMessage(writer, http.StatusBadRequest, fileScheduleMessage)
			return
		}
		saved.Enabled = *input.Enabled
	} else {
		chatChanged := saved.Agent != input.Agent
		saved.Name, saved.Description, saved.Cron = input.Name, input.Description, input.Cron
		saved.Agent, saved.Model, saved.Mode = input.Agent, input.Model, input.Mode
		saved.Prompt, saved.NewChatEachRun = input.Prompt, input.NewChatEachRun
		if input.Enabled != nil {
			saved.Enabled = *input.Enabled
		}
		if chatChanged {
			// A chat keeps the agent it started with, so another agent needs a new chat.
			saved.ChatID = ""
		}
		if err := schedule.Check(saved); err != nil {
			writeMessage(writer, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := api.store.UpdateSchedule(saved); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, view(saved))
}

func (api *schedulesAPI) handleDelete(writer http.ResponseWriter, request *http.Request) {
	saved, ok := api.found(writer, request)
	if !ok {
		return
	}
	if saved.Source == store.ScheduleFromFile {
		writeMessage(writer, http.StatusBadRequest, fileScheduleMessage)
		return
	}
	if err := api.store.DeleteSchedule(saved.ID); err != nil {
		writeAPIError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (api *schedulesAPI) handleApprove(writer http.ResponseWriter, request *http.Request) {
	saved, ok := api.found(writer, request)
	if !ok {
		return
	}
	saved.Approved = true
	if err := api.store.UpdateSchedule(saved); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, view(saved))
}

func (api *schedulesAPI) handleRun(writer http.ResponseWriter, request *http.Request) {
	saved, ok := api.found(writer, request)
	if !ok {
		return
	}
	ran, err := api.scheduler.RunNow(saved.ID)
	if err != nil {
		writeMessage(writer, http.StatusConflict, err.Error())
		return
	}
	writeJSON(writer, request, view(ran))
}

type skillStatus struct {
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	// Instructions is the skill text, so it can be copied into agents other than Claude Code.
	Instructions string `json:"instructions"`
}

func (api *schedulesAPI) handleSkillStatus(writer http.ResponseWriter, request *http.Request) {
	home, err := os.UserHomeDir()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, skillStatus{Installed: schedule.SkillInstalled(home), Path: schedule.SkillPath(home), Instructions: schedule.Skill})
}

func (api *schedulesAPI) handleInstallSkill(writer http.ResponseWriter, request *http.Request) {
	home, err := os.UserHomeDir()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	path, err := schedule.InstallSkill(home)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, skillStatus{Installed: true, Path: path, Instructions: schedule.Skill})
}
