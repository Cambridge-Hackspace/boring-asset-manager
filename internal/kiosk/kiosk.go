package kiosk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/flows"
)

// Options are how a kiosk behaves.
type Options struct {
	// Idle is how long it waits with nothing typed before it gives up a
	// run under way and starts over for the next person.
	Idle time.Duration
	// Exit lets whoever is at it leave it, with an interrupt at the home
	// screen; without it, only stopping the service does.
	Exit bool
	// Retry is how long it waits before asking a server that did not
	// answer again.
	Retry time.Duration
}

// Kiosk runs flows at a terminal.
type Kiosk struct {
	Client *Client
	Screen *Screen
	Input  *Input
	Options
	// name is who it acts as, once asked.
	name string
	// gone says the terminal went away while the kiosk waited on a server
	// that was not answering: there is nobody left to wait for.
	gone bool
}

// errLeft ends what is under way: the person gave it up, left, or the
// terminal went away.
var errLeft = errors.New("left")

// Run shows the home screen, and runs what is asked for, until the
// terminal goes away, ctx ends, or, where it may, someone leaves it.
func (k *Kiosk) Run(ctx context.Context) error {
	if k.Idle <= 0 {
		k.Idle = time.Minute
	}
	if k.Retry <= 0 {
		k.Retry = 5 * time.Second
	}
	for ctx.Err() == nil && !k.gone {
		list, err := k.home(ctx)
		if err != nil {
			if !k.unreachable(ctx, err) {
				return err
			}
			continue
		}
		line, what := k.Input.Next(ctx, k.Idle)
		switch what {
		case closed:
			return nil
		case gaveUp:
			if k.Exit {
				return nil
			}
			continue
		case leftAlone:
			// Drawn again, so that a flow made since is offered.
			continue
		}
		if line == "" {
			continue
		}
		var act error
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(list) {
			act = k.start(ctx, list[n-1], "")
		} else {
			act = k.look(ctx, line)
		}
		if act != nil && !errors.Is(act, errLeft) && !k.unreachable(ctx, act) {
			if !k.say(ctx, "Something went wrong", act.Error()) {
				return nil
			}
		}
	}
	return nil
}

// runnable are the flows a kiosk can run, of those the server lists: a
// flow that only searches has a page of its own, and one that requires a
// photo needs a camera; each is listed, saying so, and cannot be started.
type listed struct {
	Flow
	// needs is why it cannot be run here, if it cannot.
	needs string
}

func runnable(all []Flow) []listed {
	var out []listed
	for _, f := range all {
		if !f.Enabled {
			continue
		}
		l := listed{Flow: f}
		if f.Definition.SearchOnly() != nil {
			l.needs = "a search page: open it in a browser"
		}
		for _, s := range f.Definition.Steps {
			for _, q := range s.Questions {
				if q.Type == flows.QuestionPhoto && q.Required {
					l.needs = "a photo: run it in a browser"
				}
			}
		}
		out = append(out, l)
	}
	return out
}

// home draws the home screen, and gives the flows that can be started
// from it, in the order they are numbered.
func (k *Kiosk) home(ctx context.Context) ([]Flow, error) {
	if k.name == "" {
		me, err := k.Client.Me(ctx)
		if err != nil {
			return nil, err
		}
		k.name = me.Name()
	}
	all, err := k.Client.Flows(ctx)
	if err != nil {
		return nil, err
	}
	p := page{head: "BAM!", right: k.name, foot: k.Client.Base}
	w := k.Screen.Width
	var can []Flow
	var cannot []listed
	for _, l := range runnable(all) {
		if l.needs != "" {
			cannot = append(cannot, l)
			continue
		}
		can = append(can, l.Flow)
	}
	switch {
	case len(can) == 0:
		p.add(w, "Scan something to see what it is.")
		p.lines = append(p.lines, "")
		p.add(w, "There is no flow to run here yet.")
	default:
		p.add(w, "Scan something, or type a number and press Enter.")
		p.lines = append(p.lines, "")
		for i, f := range can {
			text := f.Name
			if d := strings.TrimSpace(f.Definition.Description); d != "" {
				text += ": " + d
			}
			p.item(w, i+1, text)
		}
	}
	for _, l := range cannot {
		p.lines = append(p.lines, "")
		p.add(w, l.Name+" needs "+l.needs+".")
	}
	p.ask = "> "
	k.Screen.Draw(p)
	return can, nil
}

// unreachable says the server did not answer, waits, and reports whether
// that is what err was: the caller then tries again.
func (k *Kiosk) unreachable(ctx context.Context, err error) bool {
	if !errors.Is(err, ErrUnreachable) {
		return false
	}
	p := page{head: "BAM!", right: k.name}
	p.add(k.Screen.Width, "BAM! is not answering at "+k.Client.Base+". Trying again shortly.")
	p.lines = append(p.lines, "")
	p.add(k.Screen.Width, strings.TrimPrefix(err.Error(), ErrUnreachable.Error()+": "))
	k.Screen.Draw(p)
	if _, what := k.Input.Next(ctx, k.Retry); what == closed {
		k.gone = true
	}
	return true
}

// say shows a message until Enter, or until the kiosk is left alone, and
// reports whether the terminal is still there.
func (k *Kiosk) say(ctx context.Context, head string, lines ...string) bool {
	p := page{head: head, right: k.name}
	for _, l := range lines {
		p.add(k.Screen.Width, l)
	}
	p.ask = "Press Enter. "
	k.Screen.Draw(p)
	_, what := k.Input.Next(ctx, k.Idle)
	return what != closed
}

// scanned reads what was scanned or typed as what to look up: an address
// of an asset's page or its scan page, on this server, is that asset; and
// anything else is a code as it stands.
func scanned(base, line string) string {
	u, err := url.Parse(line)
	b, berr := url.Parse(base)
	if err != nil || berr != nil || u.Scheme == "" || !strings.EqualFold(u.Host, b.Host) {
		return line
	}
	path := strings.TrimPrefix(u.Path, strings.TrimSuffix(b.Path, "/"))
	for _, prefix := range []string{"/assets/", "/scan/"} {
		if rest, ok := strings.CutPrefix(path, prefix); ok && rest != "" && !strings.Contains(rest, "/") {
			return rest
		}
	}
	return line
}

// look looks up what was scanned, shows it, and offers the flows that
// start from it: those the server lists, and no others.
func (k *Kiosk) look(ctx context.Context, line string) error {
	for {
		found, err := k.Client.Find(ctx, scanned(k.Client.Base, line))
		var refused *APIError
		if errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusForbidden) {
			if !k.say(ctx, "Not found", "Nothing here has the code "+line+".") {
				return errLeft
			}
			return nil
		}
		if err != nil {
			return err
		}
		w := k.Screen.Width
		p := page{head: found.Name, right: k.name}
		p.lines = append(p.lines, found.Lines...)
		if len(found.Flows) > 0 {
			p.lines = append(p.lines, "")
			for i, f := range found.Flows {
				p.item(w, i+1, f.Name)
			}
			p.ask = "Type a number, scan something else, or press Enter to go back. > "
		} else {
			p.ask = "Scan something else, or press Enter to go back. > "
		}
		k.Screen.Draw(p)
		next, what := k.Input.Next(ctx, k.Idle)
		if what != gotLine {
			return errLeft
		}
		if next == "" {
			return nil
		}
		if n, err := strconv.Atoi(next); err == nil && n >= 1 && n <= len(found.Flows) {
			return k.start(ctx, Flow{Slug: found.Flows[n-1].Slug, Name: found.Flows[n-1].Name}, found.ID)
		}
		// The next thing scanned: looked up in its turn.
		line = next
	}
}

// start starts a run of a flow, from an asset when one is given, and
// follows it to its end.
func (k *Kiosk) start(ctx context.Context, f Flow, assetID string) error {
	view, err := k.Client.Start(ctx, f.Slug, assetID)
	if view, err = k.settle(view, err); err != nil {
		return err
	}
	r := &run{k: k, slug: f.Slug, name: f.Name, view: view}
	err = r.follow(ctx)
	if errors.Is(err, errLeft) && !r.over {
		// Left where it was: given up, so the next person starts afresh.
		giveUp, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = k.Client.GiveUp(giveUp, f.Slug, r.view.Run.ID)
	}
	return err
}

// settle takes an answer the server refused, with the run as it is, as
// the run with that refusal to show; any other error stays one.
func (k *Kiosk) settle(view *RunView, err error) (*RunView, error) {
	var refused *APIError
	if errors.As(err, &refused) && refused.Run != nil {
		v := *refused.Run
		if v.Error == "" {
			v.Error = refused.Message
		}
		return &v, nil
	}
	if err != nil {
		return nil, err
	}
	return view, nil
}

// footRun is the help at the foot of a run's pages, on a framed screen.
const footRun = "Esc, then Enter, gives this up and starts over."

// run is a run of a flow under way at the kiosk.
type run struct {
	k    *Kiosk
	slug string
	name string
	view *RunView
	// over says the run has ended on the server: finished, or gone.
	over bool
}

// page starts the page of the step the run is on: the flow's name and how
// far along it is, the step's heading and text, and what was refused.
func (r *run) page() page {
	v, w := r.view, r.k.Screen.Width
	p := page{head: r.name, right: r.k.name, foot: footRun}
	if v.Progress != nil && v.Progress.Of > 0 {
		p.right = fmt.Sprintf("step %d of %d", v.Progress.Step, v.Progress.Of)
	}
	if v.Prompt.Title != "" {
		p.add(w, v.Prompt.Title)
	}
	if v.Prompt.Text != "" {
		p.add(w, v.Prompt.Text)
	}
	if v.Error != "" {
		if len(p.lines) > 0 {
			p.lines = append(p.lines, "")
		}
		p.add(w, "! "+v.Error)
	}
	if len(p.lines) > 0 {
		p.lines = append(p.lines, "")
	}
	return p
}

// ask draws a page and waits for a line. Left alone, or given up, the run
// ends.
func (r *run) ask(ctx context.Context, p page) (string, error) {
	r.k.Screen.Draw(p)
	line, what := r.k.Input.Next(ctx, r.k.Idle)
	if what != gotLine {
		return "", errLeft
	}
	return line, nil
}

// answer sends an answer, and takes what comes back as where the run is:
// refused, it is where it was, saying why.
func (r *run) answer(ctx context.Context, a Answer) error {
	a.Step = r.view.Prompt.Step
	for {
		view, err := r.k.Client.Answer(ctx, r.slug, r.view.Run.ID, a)
		view, err = r.k.settle(view, err)
		if err != nil && r.k.unreachable(ctx, err) {
			if r.k.gone || ctx.Err() != nil {
				return errLeft
			}
			// Asked again once it answers: an answer given twice does
			// its step once (docs/flows.md), and one the server never
			// had is given now.
			continue
		}
		var refused *APIError
		if errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusConflict) {
			r.over = true
			r.k.say(ctx, r.name, "This run is over: "+refused.Message)
			return errLeft
		}
		if err != nil {
			return err
		}
		r.view = view
		return nil
	}
}

// follow asks each step in turn until the run is done.
func (r *run) follow(ctx context.Context) error {
	for {
		var err error
		switch p := r.view.Prompt; {
		case p.Kind == flows.KindDone || r.view.Run.Finished:
			r.over = true
			return r.done(ctx)
		case p.Kind == flows.KindChooseCategory:
			err = r.chooseCategory(ctx)
		case p.Kind == flows.KindForm:
			err = r.form(ctx)
		case p.Kind == flows.KindFind:
			err = r.find(ctx)
		case p.Kind == flows.KindCreate && p.AskPlace:
			err = r.place(ctx)
		case p.Kind == flows.KindLink && len(p.FindBy) > 0:
			err = r.link(ctx)
		case p.Kind == flows.KindConfirm:
			err = r.confirm(ctx)
		default:
			// A step that asks nothing, and failed: to try again.
			err = r.retry(ctx)
		}
		if err != nil {
			return err
		}
	}
}

// done shows what the run did, until Enter or until it is left alone.
func (r *run) done(ctx context.Context) error {
	p := r.page()
	p.right = r.k.name
	for _, d := range r.view.Prompt.Done {
		p.add(r.k.Screen.Width, d.Said)
	}
	p.ask = "Press Enter for the next person. "
	r.k.Screen.Draw(p)
	if _, what := r.k.Input.Next(ctx, r.k.Idle); what == closed {
		return errLeft
	}
	return nil
}

func (r *run) chooseCategory(ctx context.Context) error {
	p := r.page()
	for i, c := range r.view.Prompt.Categories {
		p.item(r.k.Screen.Width, i+1, c.Name)
	}
	p.ask = "Type a number. > "
	line, err := r.ask(ctx, p)
	if err != nil {
		return err
	}
	n, nerr := strconv.Atoi(line)
	if nerr != nil || n < 1 || n > len(r.view.Prompt.Categories) {
		r.view.Error = "Type the number of one of these."
		return nil
	}
	return r.answer(ctx, Answer{CategoryID: r.view.Prompt.Categories[n-1].ID})
}

// form asks a form's questions one at a time, each held to what its type
// takes before the next is asked, and sends the answers together.
func (r *run) form(ctx context.Context) error {
	answers := map[string]string{}
	qs := r.view.Prompt.Questions
	for i := 0; i < len(qs); i++ {
		q := qs[i]
		if q.Type == flows.QuestionPhoto {
			// A terminal takes no photo: an optional one is left out.
			continue
		}
		problem := ""
		for {
			p := r.page()
			w := r.k.Screen.Width
			p.add(w, q.Label)
			if q.Help != "" {
				p.add(w, q.Help)
			}
			if q.Type == flows.QuestionChoice {
				p.lines = append(p.lines, "")
				for n, o := range q.Options {
					label := o.Label
					if label == "" {
						label = o.Value
					}
					p.item(w, n+1, label)
				}
			}
			if problem != "" {
				p.lines = append(p.lines, "")
				p.add(w, "! "+problem)
			}
			p.ask = hint(q) + " > "
			line, err := r.ask(ctx, p)
			if err != nil {
				return err
			}
			if line == "" {
				line = q.Default
			}
			value, why := r.read(ctx, q, line)
			if why == "" && value == "" && q.Required {
				why = "This one is needed."
			}
			if why == "" && value != "" {
				if said := q.Problem(value); said != "" {
					why = q.Label + " " + said + "."
				}
			}
			if why != "" {
				problem = why
				continue
			}
			answers[q.Key] = value
			break
		}
	}
	return r.answer(ctx, Answer{Answers: answers})
}

// hint says how a question is answered, and what Enter alone gives.
func hint(q flows.Question) string {
	var how string
	switch q.Type {
	case flows.QuestionNumber:
		how = "A number"
	case flows.QuestionDate:
		how = "A date, as 2026-10-30"
	case flows.QuestionYesNo:
		how = "y or n"
	case flows.QuestionChoice:
		how = "Type a number"
	case flows.QuestionPerson:
		how = "A name; several, with commas between"
	}
	switch {
	case q.Default != "" && how != "":
		return how + " [" + q.Default + "]"
	case q.Default != "":
		return "[" + q.Default + "]"
	}
	return how
}

// read takes what was typed as a question's answer, in the form the API
// takes it: a choice by its number or its value, yes or no however it is
// said, and people by name, as their IDs.
func (r *run) read(ctx context.Context, q flows.Question, line string) (value, problem string) {
	switch q.Type {
	case flows.QuestionYesNo:
		switch strings.ToLower(line) {
		case "y", "yes":
			return "yes", ""
		case "n", "no":
			return "no", ""
		case "":
			return "", ""
		}
		return "", "Type y or n."
	case flows.QuestionChoice:
		if line == "" {
			return "", ""
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(q.Options) {
			return q.Options[n-1].Value, ""
		}
		for _, o := range q.Options {
			if strings.EqualFold(line, o.Value) || (o.Label != "" && strings.EqualFold(line, o.Label)) {
				return o.Value, ""
			}
		}
		return "", "Type the number of one of these."
	case flows.QuestionPerson:
		var ids []string
		for _, ref := range strings.Split(line, ",") {
			if ref = strings.TrimSpace(ref); ref == "" {
				continue
			}
			id, _, err := r.k.Client.Person(ctx, r.view.Run.Values[flows.ValueCategoryID], ref)
			if err != nil {
				return "", err.Error() + "."
			}
			ids = append(ids, id)
		}
		return strings.Join(ids, ","), ""
	}
	return line, ""
}

// list adds a Find's or a Link's assets to a page, numbered, each with its
// code and, when it is past its date, since when.
func (r *run) list(p *page, assets []Asset) {
	for i, a := range assets {
		text := a.Name
		if a.Code != "" {
			text += " (" + a.Code + ")"
		}
		if a.Overdue != "" {
			text += ", past its date, " + a.Overdue
		}
		p.item(r.k.Screen.Width, i+1, text)
	}
}

// how says how a Find, or a Link, may be answered.
func how(findBy []string, listed int) string {
	var ways []string
	if contains(findBy, flows.FindScan) {
		ways = append(ways, "Scan it")
	}
	if listed > 0 {
		ways = append(ways, "type a number")
	}
	if contains(findBy, flows.FindSearch) {
		ways = append(ways, "type some of its name")
	}
	if len(ways) == 0 {
		return ""
	}
	s := strings.Join(ways, ", or ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// pick reads what was typed at a Find or a Link as what it names: one of
// the assets listed, by number; a code, where it may be scanned; or words
// to search for, where it may be searched, which narrow the list.
func (r *run) pick(ctx context.Context, line string) (assetID, code string, narrowed bool, err error) {
	p := r.view.Prompt
	if n, nerr := strconv.Atoi(line); nerr == nil && n >= 1 && n <= len(p.Assets) {
		return p.Assets[n-1].ID, "", false, nil
	}
	if contains(p.FindBy, flows.FindScan) {
		// A scanned address of an asset is its ID, which finds it as a
		// code does not.
		ref := scanned(r.k.Client.Base, line)
		if ref != line {
			return ref, "", false, nil
		}
		return "", line, false, nil
	}
	if contains(p.FindBy, flows.FindSearch) {
		view, serr := r.k.Client.Run(ctx, r.slug, r.view.Run.ID, line)
		if serr != nil {
			return "", "", false, serr
		}
		view.Error = ""
		if len(view.Prompt.Assets) == 0 {
			view.Error = "Nothing here is named " + line + "."
		}
		r.view = view
		return "", "", true, nil
	}
	r.view.Error = "Type the number of one of these."
	return "", "", true, nil
}

func (r *run) find(ctx context.Context) error {
	p := r.page()
	r.list(&p, r.view.Prompt.Assets)
	p.ask = how(r.view.Prompt.FindBy, len(r.view.Prompt.Assets)) + " > "
	line, err := r.ask(ctx, p)
	if err != nil {
		return err
	}
	if line == "" {
		return nil
	}
	id, code, narrowed, err := r.pick(ctx, line)
	if err != nil || narrowed {
		return err
	}
	if err := r.answer(ctx, Answer{AssetID: id, Code: code}); err != nil {
		return err
	}
	// A code that found nothing, where it may be searched too: the
	// words typed narrow the list, as a search does.
	if r.view.Error != "" && r.view.Prompt.Kind == flows.KindFind && code != "" && contains(r.view.Prompt.FindBy, flows.FindSearch) {
		if view, serr := r.k.Client.Run(ctx, r.slug, r.view.Run.ID, line); serr == nil && len(view.Prompt.Assets) > 0 {
			r.view = view
		}
	}
	return nil
}

func (r *run) place(ctx context.Context) error {
	p := r.page()
	p.ask = "Scan where you put it. > "
	line, err := r.ask(ctx, p)
	if err != nil {
		return err
	}
	if line == "" {
		return nil
	}
	return r.answer(ctx, Answer{PlaceCode: scanned(r.k.Client.Base, line)})
}

func (r *run) link(ctx context.Context) error {
	pr := r.view.Prompt
	p := r.page()
	w := r.k.Screen.Width
	if pr.Relation != "" && pr.Asset != nil {
		p.add(w, pr.Asset.Name+" "+pr.Relation+":")
	}
	for _, l := range pr.Linked {
		p.lines = append(p.lines, "  - "+l.Name)
	}
	if pr.Moves != "" {
		p.add(w, "Linking it moves it out of "+pr.Moves+".")
	}
	if len(pr.Linked) > 0 || pr.Moves != "" || pr.Relation != "" {
		p.lines = append(p.lines, "")
	}
	r.list(&p, pr.Assets)
	ask := how(pr.FindBy, len(pr.Assets))
	if pr.CreateIn != "" {
		ask += " Or type + and a name, to add it to " + pr.CreateIn + "."
	}
	if !pr.Required || len(pr.Linked) > 0 {
		ask += " Press Enter when done."
	}
	p.ask = strings.TrimSpace(ask) + " > "
	line, err := r.ask(ctx, p)
	if err != nil {
		return err
	}
	switch {
	case line == "" && pr.Required && len(pr.Linked) == 0:
		r.view.Error = "Link at least one."
		return nil
	case line == "":
		return r.answer(ctx, Answer{Done: true})
	case strings.HasPrefix(line, "+") && pr.CreateIn != "":
		name := strings.TrimSpace(strings.TrimPrefix(line, "+"))
		if name == "" {
			r.view.Error = "Type + and its name."
			return nil
		}
		return r.answer(ctx, Answer{Create: &NewAsset{Name: name}})
	}
	id, code, narrowed, err := r.pick(ctx, line)
	if err != nil || narrowed {
		return err
	}
	a := Answer{}
	if id != "" {
		a.AssetIDs = []string{id}
	} else {
		a.Codes = []string{code}
	}
	return r.answer(ctx, a)
}

func (r *run) confirm(ctx context.Context) error {
	p := r.page()
	for _, c := range r.view.Prompt.Coming {
		p.add(r.k.Screen.Width, c)
	}
	p.ask = "Press Enter to go on, or Esc and Enter to give up. "
	if _, err := r.ask(ctx, p); err != nil {
		return err
	}
	return r.answer(ctx, Answer{})
}

// retry shows a step that failed without asking anything, and tries it
// again on Enter.
func (r *run) retry(ctx context.Context) error {
	p := r.page()
	if r.view.Error == "" {
		p.add(r.k.Screen.Width, "This step is one a terminal cannot do.")
	}
	p.ask = "Press Enter to try again, or Esc and Enter to give up. "
	if _, err := r.ask(ctx, p); err != nil {
		return err
	}
	return r.answer(ctx, Answer{})
}
