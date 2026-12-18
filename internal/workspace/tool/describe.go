package tool

// Kind groups tools by what they do, so the interface can name a run of calls without knowing every tool by name.
type Kind uint8

const (
	KindOther Kind = iota
	KindRead
	KindEdit
	KindSearch
	KindShell
)

// Descriptor says how a tool reads in the interface: what kind of work it does and which input keys a row shows beside its name.
type Descriptor struct {
	Kind Kind
	// Summary lists the input keys a row shows, first one present wins.
	Summary []string
	// Path says the summary is a file path, which a group label counts once however often it is read or changed.
	Path bool
}

// descriptors is what the app knows about each tool it ships.
var descriptors = map[string]Descriptor{
	"read":                       {Kind: KindRead, Summary: []string{"path"}, Path: true},
	"edit":                       {Kind: KindEdit, Summary: []string{"path"}, Path: true},
	"write":                      {Kind: KindEdit, Summary: []string{"path"}, Path: true},
	"glob":                       {Kind: KindSearch, Summary: []string{"pattern", "path"}},
	"grep":                       {Kind: KindSearch, Summary: []string{"pattern", "query", "path"}},
	"shell":                      {Kind: KindShell, Summary: []string{"command"}},
	"question":                   {Kind: KindOther},
	"webfetch":                   {Kind: KindOther, Summary: []string{"url"}},
	"websearch":                  {Kind: KindSearch, Summary: []string{"query"}},
	"skill":                      {Kind: KindOther, Summary: []string{"id"}},
	"subagent":                   {Kind: KindOther, Summary: []string{"description", "task"}},
	"patch":                      {Kind: KindEdit},
	"cancel":                     {Kind: KindOther},
	"search":                     {Kind: KindSearch, Summary: []string{"query", "server"}},
	"tool_search":                {Kind: KindSearch, Summary: []string{"query", "server"}},
	"request_secret":             {Kind: KindOther, Summary: []string{"name"}},
	"execute":                    {Kind: KindOther},
	"opencode_session_rename":    {Kind: KindOther, Summary: []string{"title"}},
	"opencode_session_move":      {Kind: KindOther, Summary: []string{"directory"}},
	"opencode_session_search":    {Kind: KindSearch, Summary: []string{"query"}},
	"opencode_session_read":      {Kind: KindRead, Summary: []string{"sessionID"}},
	"opencode_session_interrupt": {Kind: KindOther, Summary: []string{"sessionID"}},
	"opencode_models":            {Kind: KindSearch, Summary: []string{"query", "provider"}},
}

// Describe returns how a tool reads in the interface. A tool the app does not ship reads as any other, with the keys a generic call is likely to carry.
func Describe(name string) Descriptor {
	if d, ok := descriptors[name]; ok {
		return d
	}
	return Descriptor{Summary: []string{"command", "path", "pattern", "query", "url"}}
}
