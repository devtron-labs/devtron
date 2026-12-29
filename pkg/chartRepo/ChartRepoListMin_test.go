package chartRepo

import (
	"testing"

	"github.com/devtron-labs/devtron/internal/util"
	chartRepoRepository "github.com/devtron-labs/devtron/pkg/chartRepo/repository"
)

type listMinChartRepoRepository struct {
	chartRepoRepository.ChartRepoRepository
}

func (listMinChartRepoRepository) FindAll() ([]*chartRepoRepository.ChartRepo, error) {
	return []*chartRepoRepository.ChartRepo{{ChartRepoFields: chartRepoRepository.ChartRepoFields{
		Id: 7, Name: "private-helm", Url: "https://charts.example", Active: true,
		UserName: "helm-bot", Password: "repo-password", SshKey: "repo-ssh-key", AccessToken: "repo-access-token",
	}}}, nil
}

func TestGetChartRepoListMinOmitsCredentials(t *testing.T) {
	logger, _ := util.NewSugardLogger()
	impl := &ChartRepositoryServiceImpl{logger: logger, repoRepository: listMinChartRepoRepository{}}
	repos, err := impl.GetChartRepoListMin()
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 {
		t.Fatalf("got %d repos, want 1", len(repos))
	}
	r := repos[0]
	if r.Id != 7 || r.Name != "private-helm" || !r.Active {
		t.Errorf("unexpected repo fields: %+v", r)
	}
	if r.UserName != "" || r.Password != "" || r.SshKey != "" || r.AccessToken != "" {
		t.Errorf("credentials returned in min list: %+v", r)
	}
}
