package fakeserver

import "time"

// seedDemo fills the account with a believable fortnight: something in every
// list and of every kind otclip shows, so that a picture of any screen has
// something to say. Nobody in it is real.
func (s *Server) seedDemo(today time.Time) {
	d := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	due := func(n int) map[string]any { return map[string]any{"date": d(n)} }
	at := func(n int, hhmm string) map[string]any { return map[string]any{"date": d(n), "time": hhmm} }
	ago := func(days int) int64 { return today.AddDate(0, 0, -days).UnixMilli() }
	type f = map[string]any
	add := func(title string, fields f) string { return s.addTask(today, title, fields) }

	home, work, garden, family := s.id("p"), s.id("p"), s.id("p"), s.id("p")
	s.projects = []map[string]any{
		{"id": home, "name": s.seal("project", home, "name", "Home"), "position": 1},
		{"id": work, "name": s.seal("project", work, "name", "Work"), "position": 2},
		{"id": garden, "name": s.seal("project", garden, "name", "Garden"), "position": 3},
		// Shared with us by someone else: never encrypted.
		{"id": family, "name": "Family", "position": 4, "owner_id": "u2", "role": "editor"},
	}
	errands, calls, waiting := s.id("l"), s.id("l"), s.id("l")
	s.labels = []map[string]any{
		{"id": errands, "name": s.seal("label", errands, "name", "errands")},
		{"id": calls, "name": s.seal("label", calls, "name", "calls")},
		{"id": waiting, "name": s.seal("label", waiting, "name", "waiting for")},
	}
	bills := s.id("s")
	s.sections = []map[string]any{{"id": bills, "name": s.seal("section", bills, "name", "Bills"), "project_id": home, "position": 1}}

	// Overdue.
	bill := add("Pay the electricity bill", f{"due": due(-2), "priority": 1, "project_id": home, "section_id": bills})
	add("Send the invoice to the printers", f{"due": due(-1), "deadline": d(0), "priority": 2, "project_id": work, "estimate_minutes": 20})

	// Today, in the order of a day.
	add("Standup notes", f{"due": at(0, "09:30"), "recurrence": "every weekday", "project_id": work, "estimate_minutes": 15})
	review := add("Review the launch checklist", f{"due": due(0), "priority": 2, "project_id": work, "estimate_minutes": 45, "energy": "deep",
		"description": "Check the rollback steps and who is on call.\n\n- [ ] staging\n- [ ] status page"})
	add("Call the dentist", f{"due": at(0, "14:00"), "priority": 3, "labels": []any{calls}, "estimate_minutes": 10, "energy": "low"})
	add("Buy milk and eggs", f{"due": due(0), "labels": []any{errands}, "estimate_minutes": 15, "energy": "low"})
	add("Water the tomatoes", f{"due": due(0), "recurrence": "every 2 days", "project_id": garden})
	hike := add("Plan Saturday’s hike", f{"due": due(0), "project_id": family, "deadline": d(3)})
	add("Pick a trail", f{"parent_id": hike, "project_id": family, "completed_at": ago(0)})
	add("Check the weather", f{"parent_id": hike, "project_id": family, "due": due(0)})
	add("Pack the lunch", f{"parent_id": hike, "project_id": family})
	add("Read chapter 3", f{"due": due(0), "evening": true, "energy": "medium"})
	add("Stretch for ten minutes", f{"due": due(0), "evening": true, "recurrence": "every day", "estimate_minutes": 10})
	add("Morning run", f{"due": due(0), "completed_at": ago(0)})

	// Upcoming.
	add("Dentist appointment", f{"due": at(1, "14:00"), "priority": 3})
	add("Draft the roadmap for next quarter", f{"due": due(1), "priority": 2, "project_id": work, "estimate_minutes": 120, "energy": "deep"})
	add("Return the library books", f{"due": due(2), "labels": []any{errands}})
	// A checklist: its subtasks open again every week.
	weekly := add("Weekly review", f{"due": due(3), "recurrence": "every week", "project_id": work, "estimate_minutes": 30, "reopen_subtasks": true})
	add("Empty the inbox", f{"parent_id": weekly, "project_id": work, "completed_at": ago(0)})
	add("Look over the calendar", f{"parent_id": weekly, "project_id": work})
	add("Pick next week’s priorities", f{"parent_id": weekly, "project_id": work})
	add("Renew passport", f{"due": due(5), "deadline": d(9), "priority": 2, "project_id": home, "origin": f{"kind": "email"}})
	add("Car service", f{"due": at(7, "09:00"), "project_id": home, "estimate_minutes": 90})
	trip := add("Plan the trip", f{"due": due(10), "project_id": home})
	add("Book flights", f{"parent_id": trip, "project_id": home})
	add("Book a hotel", f{"parent_id": trip, "project_id": home, "due": due(10)})
	add("Check passport dates", f{"parent_id": trip, "project_id": home, "completed_at": ago(1)})
	add("Submit expenses", f{"due": due(12), "project_id": work, "labels": []any{waiting}})

	// With a project and no date: in no list, found by search and views.
	add("Fix the squeaky door", f{"project_id": home, "energy": "low"})
	add("Order seeds for spring", f{"project_id": garden})
	add("Learn the new deploy tool", f{"project_id": work, "energy": "deep", "estimate_minutes": 60})

	// The Inbox: no project and no date yet.
	add("Look into a standing desk", f{"created_at": ago(6)})
	meal := add("Try a weekly meal plan", f{"created_at": ago(2), "description": "Start with three dinners."})
	add("List the dinners everyone likes", f{"parent_id": meal, "created_at": ago(2)})
	add("Reply to the landlord about the boiler", f{"created_at": ago(1), "priority": 2, "origin": f{"kind": "email"}})
	add("Gift idea: a bird feeder", f{"created_at": ago(0), "labels": []any{errands}})

	view := s.addView
	view("This week", "due <= 6 days", f{"group_by": "due", "pinned": true})
	view("Errands", "@errands", f{"group_by": "none", "sort_by": "title", "pinned": true})
	view("Work, by priority", "#Work", f{"group_by": "priority", "sort_by": "priority", "subtasks": "nested"})
	view("Home", "#Home", f{"group_by": "none", "sort_by": "due", "show_completed": true, "subtasks": "nested"})

	// Today's focus, as picked on another device this morning.
	day := today.Format(time.DateOnly)
	s.review["focus_date"] = register{day, today.UnixMilli(), "other-device"}
	s.review["focus"] = register{review + "," + bill, today.UnixMilli(), "other-device"}
}
