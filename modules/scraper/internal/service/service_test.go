package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

// fakeSource is a scripted ISourceClient.
type fakeSource struct {
	slug     string
	products []catalog.Product
	err      error
}

func (f *fakeSource) StoreSlug() string { return f.slug }
func (f *fakeSource) FetchCatalog(context.Context) ([]catalog.Product, error) {
	return f.products, f.err
}

// fakePort records how the service drove the catalog module.
type fakePort struct {
	mu         sync.Mutex
	prevCount  map[string]int
	replaced   map[string]int  // slug -> product count written
	failed     map[string]bool // slug -> MarkScrapeFailed called
	replaceErr error
}

func newFakePort() *fakePort {
	return &fakePort{prevCount: map[string]int{}, replaced: map[string]int{}, failed: map[string]bool{}}
}

func (p *fakePort) ReplaceStoreCatalog(_ context.Context, slug string, products []catalog.Product) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.replaceErr != nil {
		return 0, p.replaceErr
	}
	p.replaced[slug] = len(products)
	return len(products), nil
}

func (p *fakePort) StoreProductCount(_ context.Context, slug string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.prevCount[slug], nil
}

func (p *fakePort) MarkScrapeFailed(_ context.Context, slug string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed[slug] = true
	return nil
}

func mkProducts(n int) []catalog.Product {
	out := make([]catalog.Product, n)
	for i := range out {
		out[i] = catalog.Product{RawName: "p"}
	}
	return out
}

func TestRun_FailureIsolationAndSortedResults(t *testing.T) {
	port := newFakePort()
	svc := NewScraperService(port, []ports.ISourceClient{
		&fakeSource{slug: "bbb", products: mkProducts(3)},
		&fakeSource{slug: "aaa", err: errors.New("boom")},
		&fakeSource{slug: "ccc", products: mkProducts(2)},
	})

	res, err := svc.Run(context.Background(), scraper.RunParams{})
	require.NoError(t, err)

	// results sorted by slug regardless of goroutine completion order
	require.Len(t, res, 3)
	assert.Equal(t, []string{"aaa", "bbb", "ccc"},
		[]string{res[0].StoreSlug, res[1].StoreSlug, res[2].StoreSlug})

	// the failing source is reported but doesn't stop the others
	assert.Contains(t, res[0].Err, "boom")
	assert.True(t, port.failed["aaa"], "failed source must be flagged")

	// the healthy sources are written, and NOT flagged as failed
	assert.Equal(t, 3, port.replaced["bbb"])
	assert.Equal(t, 2, port.replaced["ccc"])
	assert.False(t, port.failed["bbb"])
	assert.False(t, port.failed["ccc"])
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	port := newFakePort()
	svc := NewScraperService(port, []ports.ISourceClient{
		&fakeSource{slug: "aaa", products: mkProducts(5)},
		&fakeSource{slug: "bbb", err: errors.New("down")},
	})

	res, err := svc.Run(context.Background(), scraper.RunParams{DryRun: true})
	require.NoError(t, err)

	assert.Empty(t, port.replaced, "dry-run must not write the catalog")
	assert.Empty(t, port.failed, "dry-run must not flag failures either")
	assert.Equal(t, 5, res[0].Count, "dry-run still reports the fetched count")
	assert.True(t, res[0].DryRun)
}

func TestRun_UnknownStore(t *testing.T) {
	svc := NewScraperService(newFakePort(), []ports.ISourceClient{&fakeSource{slug: "aaa"}})
	_, err := svc.Run(context.Background(), scraper.RunParams{StoreSlug: "zzz"})
	assert.ErrorContains(t, err, "unknown source")
}

func TestRun_SingleStoreTargetsOnlyThatStore(t *testing.T) {
	port := newFakePort()
	svc := NewScraperService(port, []ports.ISourceClient{
		&fakeSource{slug: "aaa", products: mkProducts(1)},
		&fakeSource{slug: "bbb", products: mkProducts(1)},
	})

	res, err := svc.Run(context.Background(), scraper.RunParams{StoreSlug: "aaa"})
	require.NoError(t, err)
	require.Len(t, res, 1)
	assert.Equal(t, "aaa", res[0].StoreSlug)
	assert.Contains(t, port.replaced, "aaa")
	assert.NotContains(t, port.replaced, "bbb")
}
