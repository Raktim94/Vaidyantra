package main

// Each service has one assigned provider, location and equipment pool per
// immutable schedule version. Matching names share a limit across services.
type allocation struct {
	Places        int    `json:"places"`
	Slots         int    `json:"slots"`
	Provider      string `json:"provider"`
	ProviderLimit int    `json:"providerLimit"`
	Location      string `json:"location"`
	LocationLimit int    `json:"locationLimit"`
	Resource      string `json:"resource"`
	ResourceLimit int    `json:"resourceLimit"`
}

type serviceCapacity struct {
	General  allocation `json:"general"`
	FollowUp allocation `json:"follow-up"`
}

func (c serviceCapacity) forService(service string) allocation {
	if service == "general" {
		return c.General
	}
	return c.FollowUp
}

func (c serviceCapacity) valid(window int) bool {
	for _, a := range []allocation{c.General, c.FollowUp} {
		if a.Slots < 1 || a.Slots > window || !requestKey.MatchString(a.Provider) || !requestKey.MatchString(a.Location) || !requestKey.MatchString(a.Resource) {
			return false
		}
		for _, limit := range []int{a.Places, a.ProviderLimit, a.LocationLimit, a.ResourceLimit} {
			if limit < 1 || limit > 2147483647 {
				return false
			}
		}
	}
	a, b := c.General, c.FollowUp
	return (a.Provider != b.Provider || a.ProviderLimit == b.ProviderLimit) &&
		(a.Location != b.Location || a.LocationLimit == b.LocationLimit) &&
		(a.Resource != b.Resource || a.ResourceLimit == b.ResourceLimit)
}
