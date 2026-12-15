// Package flows describes flows (docs/flows.md, #121): guided pages for doing
// one everyday thing with assets, such as filing a new one or finishing with
// one, built from an ordered list of configurable steps. It checks a flow
// before it is saved, renders its templates, and decides which step comes
// next. It touches no database: what a step does is done by the API, as the
// person running the flow.
package flows

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/generators"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/rbac"
)

// Version is the version of the definition this package writes and reads:
// 2, in which a Form asks only its own questions and a Set fields step
// puts values into an asset's fields (#174). UpgradeV1 converts version 1.
const Version = 2

// The kinds of step.
const (
	KindChooseCategory = "choose_category"
	KindForm           = "form"
	KindSetFields      = "set_fields"
	KindFind           = "find"
	KindCreate         = "create"
	KindLink           = "link"
	KindLabel          = "label"
	KindChange         = "change"
	KindConfirm        = "confirm"
	KindDone           = "done"
	KindSearch         = "search"
)

// Kinds lists the kinds of step, in the order an editor offers them.
var Kinds = []string{KindChooseCategory, KindForm, KindSetFields, KindFind, KindCreate, KindLink, KindLabel, KindChange, KindConfirm, KindDone, KindSearch}

// Definition is what a flow does: the categories it files into or takes
// from, and its steps, in order.
type Definition struct {
	Version int `json:"version"`
	// Description is one line of instructions, for its poster.
	Description string   `json:"description,omitempty"`
	CategoryIDs []string `json:"category_ids"`
	Steps       []Step   `json:"steps"`
	// LeaveUntil is the key of a date field: what the flow files is
	// overdue once that date has passed, and announced as such once.
	LeaveUntil string `json:"leave_until,omitempty"`
	// Public lets signed-out visitors run it, as the public role, such as
	// on a kiosk (#397). Only a flow that only searches may be public.
	Public bool `json:"public,omitempty"`
}

// SearchOnly is the Search step of a flow whose one step it is, or nil.
func (d *Definition) SearchOnly() *Step {
	if len(d.Steps) == 1 && d.Steps[0].Kind == KindSearch {
		return &d.Steps[0]
	}
	return nil
}

// ResultColumns are what a Search step's results may show beside each
// asset's name, in the order the asset list shows them.
var ResultColumns = []string{"where", "categories", "stock", "codes"}

// The least and most time a Search step waits, unused, before it clears.
const (
	MinResetAfter = 10
	MaxResetAfter = 86400
)

// Step is one step of a flow. Which of its settings apply depends on its
// kind; the others are ignored.
type Step struct {
	// ID names the step, unique in the flow.
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
	// Text is shown with the step, a template: what Confirm asks, what Done
	// says.
	Text string `json:"text,omitempty"`
	// When, if set, shows the step only when it holds.
	When *Condition `json:"when,omitempty"`

	// Choose category: the categories offered, of the flow's (all of them
	// when empty), or one fixed category, skipping the choice.
	Categories []string `json:"categories,omitempty"`
	Fixed      string   `json:"fixed,omitempty"`

	// Form: its questions, in the order asked. Each answer is the run's
	// value of the question's key.
	Questions []Question `json:"questions,omitempty"`

	// Set fields: the asset's fields to set, each to a template, and its
	// photo, a photo question's answer ("{photo}"). Before a Create it
	// fills the new asset's fields as it is filed; after a Find or Create
	// it updates that asset.
	Fields []FieldValue `json:"fields,omitempty"`
	Photo  string       `json:"photo,omitempty"`

	// Find: how to find the asset (scan, search, list), and what narrows
	// the assets found: those a flow filed (by its ID, this one's or
	// another's, such as Leave something's for Collect it), and those with
	// a field matching a value.
	FindBy  []string `json:"find_by,omitempty"`
	FiledBy string   `json:"filed_by,omitempty"`
	Match   *Match   `json:"match,omitempty"`

	// Create: the new asset's name, a template, and where to place it.
	// Confirm files it as confirmed rather than as a draft, where its
	// category uses review states (docs/review.md).
	Name     string    `json:"name,omitempty"`
	Location *Location `json:"location,omitempty"`
	Confirm  bool      `json:"confirm,omitempty"`
	// Code gives the new asset the next code of a series (#409), which
	// {code} then is; without it Create files it with no code.
	Code *CodeSeries `json:"code,omitempty"`

	// Link (#264): the relation type it links the asset by, and which way
	// it reads: outgoing, the asset is the link's from end, read by the
	// type's name ("contains"), and otherwise by its inverse ("contained
	// in"). What it links to the runner finds, as Find says, or the flow
	// names (Assets). Repeat links any number, not one; Required refuses
	// none; AllowCreate lets the runner file something new to link to,
	// with only a name, in CreateCategory.
	RelationType   string    `json:"relation_type,omitempty"`
	Outgoing       bool      `json:"outgoing,omitempty"`
	Find           *LinkFind `json:"find,omitempty"`
	Assets         []string  `json:"assets,omitempty"`
	Repeat         bool      `json:"repeat,omitempty"`
	Required       bool      `json:"required,omitempty"`
	AllowCreate    bool      `json:"allow_create,omitempty"`
	CreateCategory string    `json:"create_category,omitempty"`

	// Label: what to do with the asset's label.
	Label *Label `json:"label,omitempty"`

	// Change: what happens to the asset, in order.
	Changes []Change `json:"changes,omitempty"`

	// Search (#397): a search box over the flow's categories, whose
	// results are the asset list's. Filter, plain words or a query
	// (docs/data-model.md#queries), narrows every search; Columns are what
	// the results show beside each name (where and categories when none
	// are chosen); ResetAfter, in seconds, clears the search after that
	// long unused, for a kiosk, and 0 never does.
	Filter     string   `json:"filter,omitempty"`
	Columns    []string `json:"columns,omitempty"`
	ResetAfter int      `json:"reset_after,omitempty"`
}

// Condition holds when a value of the run is, is not, is set or is not
// set: {"value": "category_id", "op": "is", "to": "<id>"}.
type Condition struct {
	Value string `json:"value"`
	Op    string `json:"op"`
	To    string `json:"to,omitempty"`
}

// The operators of a condition.
const (
	OpIs    = "is"
	OpIsNot = "is_not"
	OpSet   = "set"
	OpUnset = "unset"
)

// Question is one thing a Form asks. Its answer is the run's value of its
// key, for templates, and for a Set fields step to put in a field.
type Question struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Type is what is asked for (QuestionText when empty); Options, the
	// choices of a choice question.
	Type    string   `json:"type,omitempty"`
	Options []Option `json:"options,omitempty"`
	// Default is a template: a fixed value, {today}, or an earlier answer.
	Default  string `json:"default,omitempty"`
	Required bool   `json:"required,omitempty"`
}

// The types of question. A yes/no question's answer is yes or no; a
// photo's is the file's name, the photo itself being added by the page
// that took it once the asset it is of exists (docs/flows.md).
const (
	QuestionText     = "text"
	QuestionLongText = "long_text"
	QuestionNumber   = "number"
	QuestionDate     = "date"
	QuestionYesNo    = "yes_no"
	QuestionChoice   = "choice"
	QuestionPhoto    = "photo"
	// QuestionPerson asks for people, for a person field
	// (docs/data-model.md#person-fields): its answer is their user IDs,
	// separated by commas.
	QuestionPerson = "person"
)

// QuestionTypes lists the types of question, in the order an editor
// offers them.
var QuestionTypes = []string{QuestionText, QuestionLongText, QuestionNumber, QuestionDate, QuestionYesNo, QuestionChoice, QuestionPerson, QuestionPhoto}

// Option is one choice of a choice question: its value, the answer, and
// how it is shown (as the value, when empty).
type Option struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// Problem says why an answer does not suit a question, or is empty when it
// does. An empty answer suits any.
func (q *Question) Problem(answer string) string {
	if answer == "" {
		return ""
	}
	switch q.Type {
	case QuestionNumber:
		if _, err := strconv.ParseFloat(answer, 64); err != nil {
			return "is a number"
		}
	case QuestionDate:
		if _, err := time.Parse("2006-01-02", answer); err != nil {
			return "is a date, as 2026-10-30"
		}
	case QuestionYesNo:
		if answer != "yes" && answer != "no" {
			return "is yes or no"
		}
	case QuestionChoice:
		if !slices.ContainsFunc(q.Options, func(o Option) bool { return o.Value == answer }) {
			return "is one of its choices"
		}
	case QuestionPerson:
		for _, id := range strings.Split(answer, ",") {
			if id = strings.TrimSpace(id); id == "" || len(id) > 36 || strings.ContainsFunc(id, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-')
			}) {
				return "is people, chosen by name"
			}
		}
	}
	return ""
}

// FieldValue is one row of a Set fields step: the key of an asset field,
// and the value to give it, a template.
type FieldValue struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// Match narrows what Find finds to assets whose field Field has the value
// Value, a template ("{owner}").
type Match struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// LinkFind is how a Link step finds what to link to, as Find finds: by
// scan, search or list, among the assets in Categories or below them (in
// any category when it names none), narrowed to those a flow filed and
// those whose field matches a value.
type LinkFind struct {
	FindBy     []string `json:"find_by"`
	Categories []string `json:"categories,omitempty"`
	FiledBy    string   `json:"filed_by,omitempty"`
	Match      *Match   `json:"match,omitempty"`
}

// Location is where Create places the asset: a fixed place, or one the
// person scans.
type Location struct {
	Mode    string `json:"mode"` // fixed or scan
	AssetID string `json:"asset_id,omitempty"`
}

// The ways of placing an asset.
const (
	PlaceFixed = "fixed"
	PlaceScan  = "scan"
)

// Label is what a Label step does with the asset's label: prints it to a
// printer or pool, adds it to the print queue, or shows its code on screen.
// TemplateID is the template to use; empty, the category's.
type Label struct {
	Mode        string `json:"mode"`
	Destination string `json:"destination,omitempty"` // printer:<id> or pool:<id>
	TemplateID  string `json:"template_id,omitempty"`
}

// The ways of handling a label.
const (
	LabelPrint = "print"
	LabelQueue = "queue"
	LabelShow  = "show"
)

// Change is one thing a Change step does to the asset.
type Change struct {
	Kind string `json:"kind"`
	// Condition and Note, for ChangeCondition.
	Condition string `json:"condition,omitempty"`
	Note      string `json:"note,omitempty"`
	// AssetID is the place, for ChangePlace.
	AssetID string `json:"asset_id,omitempty"`
	// CategoryID, for ChangeCategory.
	CategoryID string `json:"category_id,omitempty"`
	// Hook is the key of a hook to trigger, for ChangeHook.
	Hook string `json:"hook,omitempty"`
}

// The changes a Change step can make. Archiving is how bam removes an
// asset: it is kept, out of the lists, and can be restored. Setting its
// fields is a Set fields step's work (#174). Confirming confirms it where
// its categories use review states (docs/review.md), and does nothing
// elsewhere.
const (
	ChangeConfirm   = "confirm"
	ChangeArchive   = "archive"
	ChangeCondition = "condition"
	ChangeBorrow    = "borrow"
	ChangeReturn    = "return"
	ChangePlace     = "place"
	ChangeCategory  = "category"
	ChangeHook      = "hook"
)

// The ways Find finds an asset.
const (
	FindScan   = "scan"
	FindSearch = "search"
	FindList   = "list"
)

// The values every run has, and those its steps set.
const (
	ValueToday      = "today"
	ValueNow        = "now"
	ValueUser       = "user"
	ValueFlow       = "flow"
	ValueCategory   = "category"
	ValueCategoryID = "category_id"
	ValueAsset      = "asset"
	ValueAssetID    = "asset_id"
	ValueCode       = "code"
	// ValueLinked is the names of what a Link step linked the asset to.
	ValueLinked = "linked"
)

// builtIn are the values a run has from the start.
var builtIn = []string{ValueToday, ValueNow, ValueUser, ValueFlow}

// Values are a run's values, by name.
type Values map[string]string

// Start is a run's values as it begins: the date and time, who runs it,
// the flow, and the category when the flow has only one.
func Start(flow, user string, now time.Time, d *Definition, categoryName func(string) string) Values {
	v := Values{
		ValueToday: now.Format("2006-01-02"),
		ValueNow:   now.Format("2006-01-02 15:04"),
		ValueUser:  user,
		ValueFlow:  flow,
	}
	if len(d.CategoryIDs) == 1 {
		v[ValueCategoryID] = d.CategoryIDs[0]
		v[ValueCategory] = categoryName(d.CategoryIDs[0])
	}
	return v
}

// reference is a value named in a template: {name}, or a date counted from
// the run's own today, {today+3m}.
var reference = regexp.MustCompile(`\{([a-z][a-z0-9_]*)([+-][0-9]+[dwmy])?\}`)

// counted is anything written as a value with a sign after its name,
// well formed or not, so that a period that does not read is refused when
// the flow is saved rather than printed as it was typed.
var counted = regexp.MustCompile(`\{([a-z][a-z0-9_]*)[ \t]*([+-][^{}]*)\}`)

// periodOf reads a period: a sign, a whole number, and d days, w weeks,
// m months or y years, as the search language writes a time from now.
var periodOf = regexp.MustCompile(`^([+-])([0-9]+)([dwmy])$`)

// Period is how a date counted from today is written, for messages.
const Period = "a sign, a whole number and d, w, m or y, such as {today+3m}"

// Shift is the day a period from day: "2026-11-30" and "+3m" give
// "2027-02-28". Months and years keep the day of the month where the
// month they land in has it, and take that month's last day where it does
// not, so a date to collect by never slips into the month after. It is
// empty when day is not a date, the period does not read, or the day it
// comes to is past what a date holds.
func Shift(day, period string) string {
	t, err := time.Parse("2006-01-02", day)
	m := periodOf.FindStringSubmatch(period)
	if err != nil || m == nil {
		return ""
	}
	n, err := strconv.Atoi(m[2])
	if err != nil || n > 100000 {
		return ""
	}
	if m[1] == "-" {
		n = -n
	}
	var out time.Time
	switch m[3] {
	case "d":
		out = t.AddDate(0, 0, n)
	case "w":
		out = t.AddDate(0, 0, 7*n)
	case "m":
		out = addMonths(t, n)
	case "y":
		out = addMonths(t, 12*n)
	}
	if out.Year() < 1 || out.Year() > 9999 {
		return ""
	}
	return out.Format("2006-01-02")
}

// addMonths is t, n months on, on the same day of the month or the last
// day of a month too short to have it.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(t.Day(), last), 0, 0, 0, 0, time.UTC)
}

// Render fills a template's {name}s with the run's values. A value the run
// has not set is empty. A period counts from the run's own today, the day
// it began, so {today} and {today+3m} never disagree within a run.
func Render(template string, v Values) string {
	return reference.ReplaceAllStringFunc(template, func(m string) string {
		g := reference.FindStringSubmatch(m)
		switch {
		case g[2] == "":
			return v[g[1]]
		case g[1] == ValueToday:
			return Shift(v[ValueToday], g[2])
		}
		return ""
	})
}

// References lists the values a template names, in order. A date counted
// from today names today.
func References(template string) []string {
	var out []string
	for _, m := range reference.FindAllStringSubmatch(template, -1) {
		out = append(out, m[1])
	}
	return out
}

// PeriodProblems says what is wrong with each date a template counts: one
// counted from anything but today, and one whose period does not read.
func PeriodProblems(template string) []string {
	var out []string
	for _, m := range counted.FindAllStringSubmatch(template, -1) {
		switch {
		case m[1] != ValueToday:
			out = append(out, fmt.Sprintf("{%s%s} counts from {%s}, and only {today} can be counted from", m[1], m[2], m[1]))
		case Shift("2000-01-01", m[2]) == "":
			out = append(out, fmt.Sprintf("{today%s} is not a date counted from today: after today comes %s", m[2], Period))
		}
	}
	return out
}

// OnlyPeriod reports whether a template is one date counted from today
// and nothing else, so that it can be held to what a fixed date is.
func OnlyPeriod(template string) bool {
	g := reference.FindStringSubmatch(template)
	return g != nil && g[0] == template && g[1] == ValueToday && g[2] != ""
}

// periodSample stands for a date counted from today where a fixed value
// is checked against what it is put into.
const periodSample = "2026-01-31"

// PhotoQuestion is the key of the photo question a Set fields step's photo
// names ("{photo}"), or empty when it names none.
func (s *Step) PhotoQuestion() string {
	if refs := References(s.Photo); len(refs) == 1 && s.Photo == "{"+refs[0]+"}" {
		return refs[0]
	}
	return ""
}

// Holds reports whether a condition holds for these values; no condition
// always does.
func (c *Condition) Holds(v Values) bool {
	if c == nil {
		return true
	}
	switch c.Op {
	case OpIs:
		return v[c.Value] == c.To
	case OpIsNot:
		return v[c.Value] != c.To
	case OpSet:
		return v[c.Value] != ""
	case OpUnset:
		return v[c.Value] == ""
	}
	return false
}

// Next is the index of the first step from i on whose condition holds, or
// len(Steps) when none does.
func (d *Definition) Next(i int, v Values) int {
	for ; i < len(d.Steps); i++ {
		if d.Steps[i].When.Holds(v) {
			return i
		}
	}
	return len(d.Steps)
}

// Asks reports whether a step is a screen that asks the person something:
// not Done, and not one that does its work as soon as it is reached.
func (s *Step) Asks() bool { return s.Kind != KindDone && !s.Auto() }

// Ahead counts the steps after i that ask something and whose condition
// holds on v (#166). A step whose condition depends on an answer not yet
// given counts once it holds, so a run's total can grow as it goes.
func (d *Definition) Ahead(i int, v Values) int {
	n := 0
	for j := i + 1; j < len(d.Steps); j++ {
		if d.Steps[j].Asks() && d.Steps[j].When.Holds(v) {
			n++
		}
	}
	return n
}

// Auto reports whether a step does its work as soon as it is reached,
// asking nothing.
func (s *Step) Auto() bool {
	switch s.Kind {
	case KindLabel, KindChange, KindSetFields:
		return true
	case KindLink:
		// Linking to what the flow names asks nothing.
		return s.Find == nil
	case KindChooseCategory:
		return s.Fixed != ""
	case KindCreate:
		return s.Location == nil || s.Location.Mode != PlaceScan
	}
	return false
}

// CodeSeries is the series a Create continues for each asset it files: the
// type of code, and an example of the series, such as WM-0001. After
// WM-0041 comes WM-0042, whatever other series the type has, and the
// first of a series nothing has begun is the example itself.
type CodeSeries struct {
	Type string `json:"type"`
	Like string `json:"like"`
}

// The places a Set fields step can be, which decide what it sets.
const (
	// OnNew is before a Create, with no asset yet: it fills the new
	// asset's fields as it is filed.
	OnNew = "new"
	// OnFound and OnFiled are after a Find or a Create: it updates the
	// asset found, or filed.
	OnFound = "found"
	OnFiled = "filed"
)

// SetsOn says what the Set fields step at i sets: the new asset the next
// Create files, when a Create comes after it before any Find (OnNew), or
// else the asset the nearest Find or Create before it found or filed
// (OnFound, OnFiled); empty when there is neither.
func (d *Definition) SetsOn(i int) string {
	for _, s := range d.Steps[i+1:] {
		if s.Kind == KindCreate {
			return OnNew
		}
		if s.Kind == KindFind {
			break
		}
	}
	for j := i - 1; j >= 0; j-- {
		switch d.Steps[j].Kind {
		case KindFind:
			return OnFound
		case KindCreate:
			return OnFiled
		}
	}
	return ""
}

// Permissions are those a flow uses: whoever saves it must hold each, so it
// never offers more than they could do.
func (d *Definition) Permissions() []string {
	set := map[string]bool{}
	for _, s := range d.Steps {
		switch s.Kind {
		case KindSearch:
			set[rbac.PermAssetsRead] = true
		case KindFind:
			set[rbac.PermAssetsRead] = true
			if slices.Contains(s.FindBy, FindScan) {
				set[rbac.PermAssetsScan] = true
			}
		case KindCreate, KindSetFields:
			set[rbac.PermAssetsWrite] = true
			if s.Kind == KindCreate && s.Confirm {
				set[rbac.PermAssetsConfirm] = true
			}
		case KindLink:
			set[rbac.PermAssetsWrite] = true
			if s.Find != nil {
				set[rbac.PermAssetsRead] = true
				if slices.Contains(s.Find.FindBy, FindScan) {
					set[rbac.PermAssetsScan] = true
				}
			}
		case KindLabel:
			if s.Label != nil && s.Label.Mode != LabelShow {
				set[rbac.PermLabelsPrint] = true
			}
		case KindChange:
			for _, c := range s.Changes {
				set[changePermission(c.Kind)] = true
			}
		}
	}
	delete(set, "")
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func changePermission(kind string) string {
	switch kind {
	case ChangeArchive:
		return rbac.PermAssetsDelete
	case ChangeCondition:
		return rbac.PermAssetsReport
	case ChangeBorrow, ChangeReturn:
		return rbac.PermAssetsBorrow
	case ChangePlace, ChangeCategory:
		return rbac.PermAssetsWrite
	case ChangeHook:
		return rbac.PermAssetsHook
	case ChangeConfirm:
		return rbac.PermAssetsConfirm
	}
	return ""
}

// Catalog is what a flow's settings may name, as the instance has it: the
// categories, the keys of the fields their assets record (own and
// inherited, across all the flow's categories), label templates, printers
// and pools as destinations, hooks by key, flows by ID, relation types by
// ID, and assets (for places, and what a Link step links to).
type Catalog struct {
	Flows        map[string]bool
	Categories   map[string]bool
	Fields       map[string]bool
	DateFields   map[string]bool
	Templates    map[string]bool
	Destinations map[string]bool
	Hooks        map[string]bool
	// RelationTypes are the relation types a Link step may link by, by ID.
	RelationTypes map[string]RelationType
	Asset         func(id string) bool
	// Names are the categories' names, by ID, and Labels the fields', by
	// key, to say what is missing.
	Names  map[string]string
	Labels map[string]string
	// Required lists, by the ID of each of the flow's categories, the keys
	// of the fields its assets must have, own and inherited.
	Required map[string][]string
	// Suits says why a fixed value does not suit a field, if it does not.
	Suits func(field, value string) error
	// FieldsIn lists the keys of the fields assets in any of these
	// categories record, own and inherited (every field, given none), for
	// what a Link step finds by; RequiredIn, the labels of the fields a
	// category requires, own and inherited, for what a Link step files.
	FieldsIn   func(categoryIDs []string) map[string]bool
	RequiredIn func(categoryID string) []string
}

// RelationType is what saving a Link step needs to know of a relation
// type: whether it holds each thing in one place only (Single), so that
// linking it again moves it, and whether it reads the same both ways.
type RelationType struct {
	Single, Symmetric bool
}

// Problem is something that stops a flow being saved, by the step at fault
// (empty for the flow as a whole).
type Problem struct {
	Step    string `json:"step,omitempty"`
	Message string `json:"message"`
}

func (p Problem) String() string {
	if p.Step == "" {
		return p.Message
	}
	return fmt.Sprintf("step %s: %s", p.Step, p.Message)
}

var (
	stepID      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	questionKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// MaxSteps is the most steps a flow has.
const MaxSteps = 50

// V1Refused is why a version 1 definition is refused, saying what changed.
const V1Refused = "the definition is version 1, which this server no longer takes: in version 2 a Form asks only its own questions " +
	"(its fields, ask_name and ask_photo became questions), and a Set fields step (set_fields) sets the asset's fields, " +
	"in place of Change's fields; give version 2, or import it in a package, which converts it"

// Check lists what stops a flow being saved: every step well formed, every
// category, field, template, printer, place and hook it names existing,
// every template and condition naming only values set before it, and
// every field a category Create may file into requires set before it.
func (d *Definition) Check(c Catalog) []Problem {
	var out []Problem
	flowWide := func(format string, args ...any) { out = append(out, Problem{Message: fmt.Sprintf(format, args...)}) }
	switch d.Version {
	case Version:
	case 1:
		flowWide("%s", V1Refused)
	default:
		flowWide("the definition is version %d; this server reads version %d", d.Version, Version)
	}
	if len(d.CategoryIDs) == 0 {
		flowWide("a flow needs at least one category to file into or take from")
	}
	flowCats := map[string]bool{}
	for _, id := range d.CategoryIDs {
		if !c.Categories[id] {
			flowWide("no category has the ID %q", id)
		}
		flowCats[id] = true
	}
	if len(d.Steps) == 0 {
		flowWide("a flow needs at least one step")
	}
	if len(d.Steps) > MaxSteps {
		flowWide("a flow has at most %d steps", MaxSteps)
	}
	if d.LeaveUntil != "" && !c.DateFields[d.LeaveUntil] {
		flowWide("its date to collect by, %q, is not a date field its categories record", d.LeaveUntil)
	}

	// What is set so far, as the steps go: names the run has from the
	// start, and those earlier steps set.
	set := map[string]bool{}
	for _, n := range builtIn {
		set[n] = true
	}
	if len(d.CategoryIDs) == 1 {
		set[ValueCategory], set[ValueCategoryID] = true, true
	}
	// The categories a Create may file into, as the last Choose category
	// offers them; the photo questions asked so far; and the fields Set
	// fields steps fill for the next Create, each under its condition.
	filing := d.CategoryIDs
	photos := map[string]bool{}
	type filling struct {
		when *Condition
		keys []string
	}
	var pending []filling
	fieldsKnown := false
	ids := map[string]bool{}
	for i, s := range d.Steps {
		bad := func(format string, args ...any) {
			out = append(out, Problem{Step: s.ID, Message: fmt.Sprintf(format, args...)})
		}
		known := func(name string) bool { return set[name] || (fieldsKnown && c.Fields[name]) }
		uses := func(what, template string) {
			for _, ref := range References(template) {
				if !known(ref) {
					bad("%s names {%s}, which no earlier step sets", what, ref)
				}
			}
			for _, p := range PeriodProblems(template) {
				bad("%s: %s", what, p)
			}
		}
		if !stepID.MatchString(s.ID) {
			bad("a step's ID is 1 to 32 lowercase letters, digits and _, starting with a letter")
		} else if ids[s.ID] {
			bad("another step has the ID %q", s.ID)
		}
		ids[s.ID] = true
		if s.When != nil {
			switch s.When.Op {
			case OpIs, OpIsNot, OpSet, OpUnset:
			default:
				bad("a condition's op is is, is_not, set or unset")
			}
			if !known(s.When.Value) {
				bad("its condition names %q, which no earlier step sets", s.When.Value)
			}
			if s.When.Value == ValueCategoryID && (s.When.Op == OpIs || s.When.Op == OpIsNot) && !flowCats[s.When.To] {
				bad("its condition names a category the flow does not use")
			}
		}
		needsCategory := func() {
			if !set[ValueCategoryID] {
				bad("it needs a category: choose one in an earlier step, or give the flow only one")
			}
		}
		needsAsset := func() {
			if !set[ValueAssetID] {
				bad("it needs an asset: find or create one in an earlier step")
			}
		}
		uses("its text", s.Text)
		uses("its title", s.Title)
		switch s.Kind {
		case KindChooseCategory:
			for _, id := range s.Categories {
				if !flowCats[id] {
					bad("it offers a category the flow does not use")
				}
			}
			if s.Fixed != "" && !flowCats[s.Fixed] {
				bad("its fixed category is not one the flow uses")
			}
			switch {
			case s.Fixed != "":
				filing = []string{s.Fixed}
			case len(s.Categories) > 0:
				filing = s.Categories
			default:
				filing = d.CategoryIDs
			}
			set[ValueCategory], set[ValueCategoryID] = true, true
		case KindForm:
			seen := map[string]bool{}
			for _, q := range s.Questions {
				switch {
				case !questionKey.MatchString(q.Key):
					bad("a question's key is lowercase letters, digits and _, starting with a letter")
				case slices.Contains(builtIn, q.Key) || isStepValue(q.Key):
					bad("the question %q has the name of a value every run has, or a step sets", q.Key)
				case seen[q.Key]:
					// An earlier step's may be asked again, as by forms
					// shown for different categories: the later answer
					// is the value.
					bad("the question %q is asked twice", q.Key)
				}
				if strings.TrimSpace(q.Label) == "" {
					bad("the question %q needs a label", q.Key)
				}
				if !slices.Contains(QuestionTypes, q.Type) && q.Type != "" {
					bad("the question %q is of a type there is not: %s", q.Key, strings.Join(QuestionTypes, ", "))
				}
				if q.Type == QuestionChoice {
					values := map[string]bool{}
					for _, o := range q.Options {
						if strings.TrimSpace(o.Value) == "" {
							bad("each choice of %q needs a value", q.Key)
						} else if values[o.Value] {
							bad("the question %q offers %q twice", q.Key, o.Value)
						}
						values[o.Value] = true
					}
					if len(q.Options) == 0 {
						bad("the question %q needs choices to choose from", q.Key)
					}
				} else if len(q.Options) > 0 {
					bad("only a choice question has choices: %q", q.Key)
				}
				uses("the default of "+q.Key, q.Default)
				// A period that does not read is said once, by uses, and
				// not again as text that does not suit the question.
				if len(References(q.Default)) == 0 && len(PeriodProblems(q.Default)) == 0 {
					if p := q.Problem(q.Default); p != "" {
						bad("the default of %q %s", q.Key, p)
					}
				} else if OnlyPeriod(q.Default) {
					// A date counted from today is a date, whatever day it
					// comes to, so it is held to the question as one is.
					if p := q.Problem(periodSample); p != "" {
						bad("the default of %q is a date, %s, and the question's answer %s", q.Key, q.Default, p)
					}
				}
				seen[q.Key] = true
			}
			for _, q := range s.Questions {
				set[q.Key] = true
				if q.Type == QuestionPhoto {
					photos[q.Key] = true
				}
			}
		case KindSetFields:
			on := d.SetsOn(i)
			onNew := on == OnNew
			if on == "" {
				bad("it sets fields on nothing: put it before a Create, or after a Find or Create")
			}
			if len(s.Fields) == 0 && s.Photo == "" {
				bad("it needs at least one field to set")
			}
			seen := map[string]bool{}
			var keys []string
			for _, row := range s.Fields {
				switch {
				case row.Field == "":
					bad("choose the field each row sets")
					continue
				case !c.Fields[row.Field]:
					bad("no field the flow's categories record has the key %q", row.Field)
				case seen[row.Field]:
					bad("it sets %s twice", c.label(row.Field))
				}
				seen[row.Field] = true
				keys = append(keys, row.Field)
				uses("the value of "+row.Field, row.Value)
				if len(References(row.Value)) == 0 && len(PeriodProblems(row.Value)) == 0 && row.Value != "" && c.Suits != nil && c.Fields[row.Field] {
					if err := c.Suits(row.Field, row.Value); err != nil {
						bad("%s cannot be %q: %v", c.label(row.Field), row.Value, err)
					}
				} else if OnlyPeriod(row.Value) && c.Suits != nil && c.Fields[row.Field] {
					if err := c.Suits(row.Field, periodSample); err != nil {
						bad("%s cannot be %s, which is a date: %v", c.label(row.Field), row.Value, err)
					}
				}
			}
			if s.Photo != "" {
				if q := s.PhotoQuestion(); q == "" || !photos[q] {
					bad("its photo is the answer to a photo question asked before it, such as {photo}")
				}
			}
			for _, k := range keys {
				set[k] = true
			}
			if onNew {
				pending = append(pending, filling{when: s.When, keys: keys})
			}
		case KindFind:
			if len(s.FindBy) == 0 {
				bad("it needs a way to find: scan, search or list")
			}
			for _, by := range s.FindBy {
				if by != FindScan && by != FindSearch && by != FindList {
					bad("it finds by scan, search or list, not %q", by)
				}
			}
			if s.FiledBy != "" && !c.Flows[s.FiledBy] {
				bad("it looks among what a flow filed, but no flow has the ID %q", s.FiledBy)
			}
			if s.Match != nil {
				if !c.Fields[s.Match.Field] {
					bad("no field the flow's categories record has the key %q", s.Match.Field)
				}
				uses("its match", s.Match.Value)
			}
			set[ValueAsset], set[ValueAssetID], set[ValueCode] = true, true, true
			// The asset found brings its field values.
			fieldsKnown = true
		case KindCreate:
			needsCategory()
			if strings.TrimSpace(s.Name) == "" {
				bad("it needs a name for the new asset, such as {name} or {owner}: {what}")
			}
			uses("its name", s.Name)
			if cs := s.Code; cs != nil {
				if _, err := generators.CheckSeries(cs.Type, cs.Like); err != nil {
					bad("its code: %v", err)
				}
			}
			if l := s.Location; l != nil {
				switch {
				case l.Mode == PlaceFixed && (l.AssetID == "" || c.Asset == nil || !c.Asset(l.AssetID)):
					bad("its place is not an asset")
				case l.Mode != PlaceFixed && l.Mode != PlaceScan:
					bad("its place is fixed or scanned")
				}
			}
			// Every field a category it may file into requires is set by
			// a Set fields step before it, one with no condition or one
			// shown only for that category.
			into := filing
			if w := s.When; w != nil && w.Value == ValueCategoryID && w.Op == OpIs {
				into = []string{w.To}
			}
			for _, cat := range into {
				filled := map[string]bool{}
				for _, p := range pending {
					if p.when == nil || (p.when.Value == ValueCategoryID && p.when.Op == OpIs && p.when.To == cat) {
						for _, k := range p.keys {
							filled[k] = true
						}
					}
				}
				var missing []string
				for _, k := range c.Required[cat] {
					if !filled[k] {
						missing = append(missing, c.label(k))
					}
				}
				if len(missing) > 0 {
					name := c.Names[cat]
					if name == "" {
						name = cat
					}
					bad("%s requires %s, which no Set fields step before it sets", name, strings.Join(missing, ", "))
				}
			}
			pending = nil
			set[ValueAsset], set[ValueAssetID], set[ValueCode] = true, true, true
			// The asset filed brings its field values.
			fieldsKnown = true
		case KindLabel:
			needsAsset()
			l := s.Label
			if l == nil {
				bad("it needs to say what to do with the label: print, queue or show")
				break
			}
			switch l.Mode {
			case LabelPrint:
				if !c.Destinations[l.Destination] {
					bad("it prints to a printer or pool that does not exist")
				}
			case LabelQueue:
				if l.Destination != "" && !c.Destinations[l.Destination] {
					bad("it queues for a printer or pool that does not exist")
				}
			case LabelShow:
			default:
				bad("it prints, queues or shows the label")
			}
			if l.TemplateID != "" && !c.Templates[l.TemplateID] {
				bad("its label template does not exist")
			}
		case KindChange:
			needsAsset()
			if len(s.Changes) == 0 {
				bad("it needs at least one change")
			}
			for _, ch := range s.Changes {
				switch ch.Kind {
				case ChangeArchive, ChangeBorrow, ChangeReturn, ChangeConfirm:
				case ChangeCondition:
					switch ch.Condition {
					case "ok", "needs_maintenance", "out_of_service":
					default:
						bad("a condition is ok, needs_maintenance or out_of_service")
					}
					uses("its note", ch.Note)
				case ChangePlace:
					if ch.AssetID == "" || c.Asset == nil || !c.Asset(ch.AssetID) {
						bad("the place it moves to is not an asset")
					}
				case ChangeCategory:
					if !c.Categories[ch.CategoryID] {
						bad("the category it moves to does not exist")
					}
				case ChangeHook:
					if !c.Hooks[ch.Hook] {
						bad("no hook has the key %q", ch.Hook)
					}
				case "fields":
					bad("a Change no longer sets fields: a Set fields step does")
				default:
					bad("%q is not a change it can make", ch.Kind)
				}
			}
		case KindLink:
			needsAsset()
			t, known := c.RelationTypes[s.RelationType]
			switch {
			case s.RelationType == "":
				bad("choose the kind of link it makes")
			case !known:
				bad("no relation type has the ID %q", s.RelationType)
			case s.Repeat && t.Single && !t.Symmetric && !s.Outgoing:
				// Held in one place, it would only move from one to the next.
				bad("each link of this kind moves it out of the last, so it links to one thing only")
			}
			switch {
			case s.Find != nil && len(s.Assets) > 0:
				bad("it links to what the runner finds, or to assets the flow names, not both")
			case s.Find == nil && len(s.Assets) == 0:
				bad("it needs something to link to: let the runner find it, or name the assets")
			}
			for _, id := range s.Assets {
				if c.Asset == nil || !c.Asset(id) {
					bad("an asset it links to is not one, or is archived")
					break
				}
			}
			if f := s.Find; f != nil {
				if len(f.FindBy) == 0 {
					bad("it needs a way to find: scan, search or list")
				}
				for _, by := range f.FindBy {
					if by != FindScan && by != FindSearch && by != FindList {
						bad("it finds by scan, search or list, not %q", by)
					}
				}
				for _, id := range f.Categories {
					if !c.Categories[id] {
						bad("it finds in a category that does not exist: %q", id)
					}
				}
				if f.FiledBy != "" && !c.Flows[f.FiledBy] {
					bad("it looks among what a flow filed, but no flow has the ID %q", f.FiledBy)
				}
				if f.Match != nil {
					if c.FieldsIn == nil || !c.FieldsIn(f.Categories)[f.Match.Field] {
						bad("no field the categories it finds in record has the key %q", f.Match.Field)
					}
					uses("its match", f.Match.Value)
				}
			}
			if s.AllowCreate {
				switch {
				case s.Find == nil:
					bad("only a Link that lets the runner find what to link to can file something new")
				case s.CreateCategory == "":
					bad("choose the category something new it files goes in")
				case !c.Categories[s.CreateCategory]:
					bad("the category something new it files goes in does not exist")
				case c.RequiredIn != nil:
					// It files with a name and nothing else, as Set fields
					// before a Create would fill the rest (#174).
					if missing := c.RequiredIn(s.CreateCategory); len(missing) > 0 {
						name := c.Names[s.CreateCategory]
						if name == "" {
							name = s.CreateCategory
						}
						bad("%s requires %s, which something new it files, with only a name, would not have", name, strings.Join(missing, ", "))
					}
				}
			}
			set[ValueLinked] = true
		case KindConfirm:
		case KindDone:
			if i != len(d.Steps)-1 {
				bad("Done is the last step")
			}
		case KindSearch:
			if len(d.Steps) != 1 {
				bad("a Search step is its flow's only step")
			}
			seen := map[string]bool{}
			for _, col := range s.Columns {
				if !slices.Contains(ResultColumns, col) {
					bad("its results show where, categories, stock or codes, not %q", col)
				} else if seen[col] {
					bad("its results show %s once", col)
				}
				seen[col] = true
			}
			if s.ResetAfter != 0 && (s.ResetAfter < MinResetAfter || s.ResetAfter > MaxResetAfter) {
				bad("it clears after %d to %d seconds unused, or never", MinResetAfter, MaxResetAfter)
			}
		default:
			bad("%q is not a kind of step", s.Kind)
		}
	}
	if n := len(d.Steps); n > 0 && d.Steps[n-1].Kind != KindDone && d.SearchOnly() == nil {
		flowWide("a flow ends with a Done step")
	}
	if d.Public && d.SearchOnly() == nil {
		flowWide("only a flow whose one step is a Search can be open to signed-out visitors")
	}
	return out
}

// label is a field's label, or its key when the catalog has none.
func (c *Catalog) label(key string) string {
	if l := c.Labels[key]; l != "" {
		return l
	}
	return key
}

func isStepValue(name string) bool {
	switch name {
	case ValueCategory, ValueCategoryID, ValueAsset, ValueAssetID, ValueCode, ValueLinked:
		return true
	}
	return false
}

// stepBases are what a new step's ID is made from, by kind, as the editor
// makes them (web/src/lib/flowEditor.ts newStepID).
var stepBases = map[string]string{
	KindChooseCategory: "kind", KindForm: "form", KindSetFields: "set", KindFind: "find", KindCreate: "file",
	KindLink: "link", KindLabel: "label", KindChange: "change", KindConfirm: "confirm", KindDone: "done",
}

// NewStepID is an ID for a new step of a kind, not among those taken, as
// the editor makes them: its kind's base, then base_2, base_3 and so on.
func NewStepID(kind string, taken map[string]bool) string {
	base := stepBases[kind]
	if base == "" {
		base = "step"
	}
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		if id := fmt.Sprintf("%s_%d", base, n); !taken[id] {
			return id
		}
	}
}

// Starter is a ready-made flow to adjust.
type Starter struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Definition  Definition `json:"definition"`
}

// Starters are the ready-made flows, filing into or taking from these
// categories: Leave something, Collect it, and Add to a kit. Leave
// something asks for what it is and for each field the categories record,
// as fieldsOf gives them, and sets those fields: it is the version 1
// starter, which asked for the categories' fields, converted (UpgradeV1).
// fieldsOf may be nil, for categories that record none. Add to a kit links
// what it finds by linkType, the relation type that holds things (empty
// when there is none, for its maker to choose).
func Starters(categoryIDs []string, fieldsOf func(categoryID string) ([]FieldDef, error), linkType string) ([]Starter, error) {
	cats := append([]string{}, categoryIDs...)
	v1 := v1Definition{Version: 1, Description: "Scan to leave something here, with your name on it.", CategoryIDs: cats, Steps: []v1Step{
		{Step: Step{ID: "kind", Kind: KindChooseCategory, Title: "What are you leaving?"}},
		{Step: Step{ID: "about", Kind: KindForm, Title: "About it"}, AskName: true, NameLabel: "What is it?"},
		{Step: Step{ID: "file", Kind: KindCreate, Name: "{name}"}},
		{Step: Step{ID: "label", Kind: KindLabel, Label: &Label{Mode: LabelShow}}},
		{Step: Step{ID: "done", Kind: KindDone, Title: "Filed", Text: "{asset} is filed. Put its label on it."}},
	}}
	if len(cats) == 1 {
		v1.Steps = v1.Steps[1:]
	}
	leave, err := upgradeV1(v1, fieldsOf)
	if err != nil {
		return nil, err
	}
	collect := Definition{Version: Version, Description: "Scan to collect something you left here.", CategoryIDs: cats, Steps: []Step{
		{ID: "find", Kind: KindFind, Title: "What are you collecting?", FindBy: []string{FindScan, FindSearch, FindList}},
		{ID: "confirm", Kind: KindConfirm, Title: "Collect it?", Text: "{asset} will be taken off the list."},
		{ID: "finish", Kind: KindChange, Changes: []Change{{Kind: ChangeArchive}}},
		{ID: "done", Kind: KindDone, Title: "Collected", Text: "{asset} is collected."},
	}}
	kit := Definition{Version: Version, Description: "Scan to put something in a kit.", CategoryIDs: cats, Steps: []Step{
		{ID: "find", Kind: KindFind, Title: "What are you adding?", FindBy: []string{FindScan, FindSearch, FindList}},
		{ID: "link", Kind: KindLink, Title: "Which kit does it go in?", RelationType: linkType, Required: true,
			Find: &LinkFind{FindBy: []string{FindScan, FindSearch, FindList}}},
		{ID: "done", Kind: KindDone, Title: "Added", Text: "{asset} is in {linked}."},
	}}
	return []Starter{
		{Key: "leave", Name: "Leave something", Description: "Choose what kind of thing it is, fill in its form, set its fields from the answers, file it and label it.", Definition: leave},
		{Key: "collect", Name: "Collect it", Description: "Find it by its code, by search or from a list, then archive it.", Definition: collect},
		{Key: "kit", Name: "Add to a kit", Description: "Find it, then link it to the kit it goes in, found the same ways.", Definition: kit},
	}, nil
}
