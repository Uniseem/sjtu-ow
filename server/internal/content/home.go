package content

import (
	"github.com/Uniseem/sjtu-ow/server/internal/agenda"
)

type HomeAge struct {
	Years int `json:"years"`
	Days  int `json:"days"`
}

type HomeStatsOut struct {
	MemberCount   int      `json:"member_count"`
	ActivityCount int      `json:"activity_count"`
	FoundedOn     string   `json:"founded_on,omitempty"`
	Age           *HomeAge `json:"age,omitempty"`
	HeroImageID   *int64   `json:"hero_image_id,omitempty"`
	QQGroupURL    string   `json:"qq_group_url,omitempty"`
}

type HomeFeatureTournament struct {
	ID                   int64  `json:"id"`
	Title                string `json:"title"`
	Phase                string `json:"phase"`
	PhaseLabel           string `json:"phase_label"`
	SignupCount          int    `json:"signup_count"`
	StartsAt             string `json:"starts_at,omitempty"`
	RegistrationOpensAt  string `json:"registration_opens_at,omitempty"`
	RegistrationClosesAt string `json:"registration_closes_at,omitempty"`
	CoverImageID         *int64 `json:"cover_image_id,omitempty"`
	Facts                string `json:"facts"`
	DefaultCoverImageID  *int64 `json:"default_cover_image_id"`
}

type HomeNoticeItem struct {
	ID             int64  `json:"id"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	Month          int    `json:"month"`
	Day            int    `json:"day"`
	PublishedAtRaw string `json:"published_at_raw"`
}

type HomePageIn struct{}

type HomePageOut struct {
	Stats             *HomeStatsOut          `json:"stats"`
	FeatureTournament *HomeFeatureTournament `json:"feature_tournament,omitempty"`
	News              []*NewsItemOut         `json:"news"`
	Notices           []*HomeNoticeItem      `json:"notices"`
	Agenda            []agenda.Item          `json:"agenda"`
}
