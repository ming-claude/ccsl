package segment

// DefaultRegistry creates a Registry pre-populated with every segment group.
// It is the single source of truth for which groups exist: the icon table, the
// themes and the config TUI are all checked against it rather than repeating it.
func DefaultRegistry() *Registry {
	r := NewRegistry()

	r.Register(&ModelGroup{})
	r.Register(&GitGroup{})
	r.Register(&PRGroup{})
	r.Register(&RepoGroup{})
	r.Register(&ContextGroup{})
	r.Register(&TokensGroup{})
	r.Register(&CacheGroup{})
	r.Register(&CostGroup{})
	r.Register(&UsageGroup{})
	r.Register(&WeeklyGroup{})
	r.Register(&VersionGroup{})
	r.Register(&SessionGroup{})
	r.Register(&SpeedGroup{})
	r.Register(&DiffGroup{})
	r.Register(&ActivityGroup{})
	r.Register(&LiveGroup{})
	r.Register(&CWDGroup{})
	r.Register(&EnvGroup{})
	r.Register(&ClockGroup{})

	return r
}
