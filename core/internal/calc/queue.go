package calc

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// runLock — hisob davomida ushlab turiladigan advisory qulf. Jarayon to'satdan to'xtasa, baza
	// uni o'zi bo'shatadi: qulfsiz 'running' sikl uzilib qolgan sikl demakdir.
	runLock = int64(0x494e4458_0003)

	workEvery = 2 * time.Second
	// takeAfter — siklni avval uni yaratgan jarayon boshlaydi; shu muddatdan keyin navbat ishchisi oladi.
	takeAfter = 5 * time.Second
)

// Work navbatda qolgan sikllarni navbati bilan bajaradi va uzilib qolganlarini yopadi.
// ctx bekor bo'lguncha ishlaydi.
func (r *Runner) Work(ctx context.Context) {
	tick := time.NewTicker(workEvery)
	defer tick.Stop()
	for {
		if err := r.drain(ctx); err != nil && !errors.Is(err, ErrBusy) && ctx.Err() == nil {
			r.log.Error("hisob navbati", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// drain navbat bo'shaguncha yoki boshqa sikl band qilguncha ishlaydi.
func (r *Runner) drain(ctx context.Context) error {
	var stuck bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calc.run WHERE status = 'running')`).Scan(&stuck); err != nil {
		return err
	}
	if stuck {
		unlock, err := r.lock(ctx) // uzilganini yopadi
		if err != nil {
			return err
		}
		unlock()
	}
	for {
		var id int64
		err := r.db.QueryRow(ctx, `
			SELECT id FROM calc.run WHERE status = 'queued' AND created_at < now() - $1::interval
			ORDER BY id LIMIT 1`, takeAfter).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := r.Execute(ctx, id); err != nil {
			return err
		}
	}
}

// lock hisob qulfini oladi va oldingi jarayondan uzilib qolgan siklni 'failed' deb yopadi.
func (r *Runner) lock(ctx context.Context) (unlock func(), err error) {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, runLock).Scan(&ok); err != nil {
		conn.Release()
		return nil, err
	}
	if !ok {
		conn.Release()
		return nil, ErrBusy
	}
	unlock = func() {
		bg := context.WithoutCancel(ctx)
		if _, err := conn.Exec(bg, `SELECT pg_advisory_unlock($1)`, runLock); err != nil {
			_ = conn.Conn().Close(bg) // qulf ulanish bilan birga bo'shaydi
		}
		conn.Release()
	}
	tag, err := conn.Exec(ctx, `
		WITH dead AS (
			UPDATE calc.run SET status = 'failed', finished_at = now(), error = $1
			WHERE status = 'running' RETURNING id
		)
		UPDATE calc.run_stage s SET
			status = CASE s.status WHEN 'running' THEN 'failed' ELSE 'skipped' END,
			message = CASE s.status WHEN 'running' THEN $1 ELSE s.message END
		FROM dead WHERE s.run_id = dead.id AND s.status IN ('running', 'pending')`,
		"hisob uzilib qoldi: xizmat to'xtagan")
	if err != nil {
		unlock()
		return nil, err
	}
	if tag.RowsAffected() > 0 {
		r.log.Warn("uzilib qolgan hisob sikli yopildi")
	}
	return unlock, nil
}
