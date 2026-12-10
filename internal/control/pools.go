package control

import (
	"context"
	"time"

	"bupt.local/cli/internal/domain"
)

func (c *Controller) ComputePools(ctx context.Context, profile string, p Params) (domain.ComputePoolsReport, error) {
	if p.Bool("cached") {
		return domain.ComputePoolsReport{}, domain.E("ONLINE_REQUIRED", "算力池状态需要实时查询")
	}
	api, err := c.api(profile)
	if err != nil {
		return domain.ComputePoolsReport{}, err
	}
	provider, ok := api.(interface {
		ComputePools(context.Context) ([]domain.ComputePool, error)
	})
	if !ok {
		return domain.ComputePoolsReport{}, domain.E("UNSUPPORTED", "当前适配器未提供算力池接口")
	}
	pools, err := provider.ComputePools(ctx)
	if err != nil {
		return domain.ComputePoolsReport{}, err
	}
	return domain.ComputePoolsReport{
		ObservedAt: time.Now().UTC(),
		Pools:      pools,
	}, nil
}
