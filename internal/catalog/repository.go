package catalog

import (
	"context"
	"errors"
	"strings"

	"golang-microservice-practice/internal/storage"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CatalogRepository struct {
	DB *pgxpool.Pool
}

func NewCatalogRepository(db *pgxpool.Pool) *CatalogRepository {
	return &CatalogRepository{DB: db}
}

var (
	ErrServiceNotFound   = errors.New("service not found")
	ErrMediaNotFound     = errors.New("media not found")
	ErrMediaLimitReached = errors.New("a service can have at most 5 media items")
)

// GetServices returns all ACTIVE services along with their attached media metadata
// (2 queries total, avoiding N+1 queries).
func (r *CatalogRepository) GetServices(ctx context.Context) ([]Service, error) {
	// get all active services
	rows, err := r.DB.Query(ctx,
		"SELECT id, name, description, price, duration_minutes FROM services WHERE is_active = true ORDER BY id",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// put to slice
	list := []Service{}
	for rows.Next() {
		var s Service
		if err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.DurationMinutes); err != nil {
			return nil, err
		}
		s.Media = []ServiceMedia{}
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(list) == 0 {
		return list, nil
	}

	// join with the media
	mediaRows, err := r.DB.Query(ctx, `
		SELECT m.id, m.service_id, m.object_key, m.media_type, m.content_type, m.size_bytes, m.created_at
		FROM service_media m
		JOIN services s ON s.id = m.service_id
		WHERE s.is_active = true
		ORDER BY m.created_at ASC, m.id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer mediaRows.Close()

	// map key is service id and value is SLICE of ServiceMedia
	mediaByService := map[int64][]ServiceMedia{}
	for mediaRows.Next() {
		var m ServiceMedia
		if err := mediaRows.Scan(&m.ID, &m.ServiceID, &m.ObjectKey, &m.MediaType, &m.ContentType, &m.SizeBytes, &m.CreatedAt); err != nil {
			return nil, err
		}
		mediaByService[m.ServiceID] = append(mediaByService[m.ServiceID], m)
	}
	if err := mediaRows.Err(); err != nil {
		return nil, err
	}

	// kalau service active punya media di map mediaByService maka value / slice nya diambile untuk list.media
	for i := range list {
		if items, ok := mediaByService[list[i].ID]; ok {
			list[i].Media = items
		}
	}

	return list, nil
}

func (r *CatalogRepository) CreateService(ctx context.Context, name, description string, price, durationMinutes int) (Service, error) {
	var s Service
	err := r.DB.QueryRow(ctx,
		`INSERT INTO services (name, description, price, duration_minutes)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, description, price, duration_minutes`,
		strings.TrimSpace(name), strings.TrimSpace(description), price, durationMinutes,
	).Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.DurationMinutes)
	s.Media = []ServiceMedia{}
	return s, err
}

func (r *CatalogRepository) UpdateService(ctx context.Context, id int64, name, description string, price, durationMinutes int) (Service, error) {
	var s Service
	err := r.DB.QueryRow(ctx,
		`UPDATE services
		 SET name = $2, description = $3, price = $4, duration_minutes = $5
		 WHERE id = $1 AND is_active = true
		 RETURNING id, name, description, price, duration_minutes`,
		id, strings.TrimSpace(name), strings.TrimSpace(description), price, durationMinutes,
	).Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.DurationMinutes)

	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrServiceNotFound
	}
	if err != nil {
		return s, err
	}

	media, err := r.GetMediaForService(ctx, id)
	if err != nil {
		return s, err
	}
	s.Media = media
	return s, nil
}

func (r *CatalogRepository) DeleteService(ctx context.Context, id int64) error {
	tag, err := r.DB.Exec(ctx,
		"UPDATE services SET is_active = false WHERE id = $1 AND is_active = true",
		id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrServiceNotFound
	}
	return nil
}

// ---------- Service Media ----------


// check if the service is still active and not deleted before issuing a PUT URL
func (r *CatalogRepository) ServiceExistsActive(ctx context.Context, serviceID int64) (bool, error) {
	var exists bool
	err := r.DB.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM services WHERE id = $1 AND is_active = true)", serviceID).Scan(&exists)
	return exists, err
}

// count how  many media a service has, maximum 5 , before issuing a PUT url 
func (r *CatalogRepository) CountServiceMedia(ctx context.Context, serviceID int64) (int, error) {
	var count int
	err := r.DB.QueryRow(ctx, "SELECT COUNT(*) FROM service_media WHERE service_id = $1", serviceID).Scan(&count)
	return count, err
}

// fetch all media rows belongs to one service, used by UpdateService, so the updated service response still includes its media list
func (r *CatalogRepository) GetMediaForService(ctx context.Context, serviceID int64) ([]ServiceMedia, error) {
	rows, err := r.DB.Query(ctx,
		`SELECT id, service_id, object_key, media_type, content_type, size_bytes, created_at
		 FROM service_media
		 WHERE service_id = $1
		 ORDER BY created_at ASC, id ASC`,
		serviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ServiceMedia{}
	for rows.Next() {
		var m ServiceMedia
		if err := rows.Scan(&m.ID, &m.ServiceID, &m.ObjectKey, &m.MediaType, &m.ContentType, &m.SizeBytes, &m.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// safely insert a new service media row after the browser finishes uploading to GCS
func (r *CatalogRepository) AddServiceMedia(ctx context.Context, serviceID int64, objectKey, mediaType, contentType string, sizeBytes int64) (ServiceMedia, error) {
	var m ServiceMedia

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return m, err
	}
	defer tx.Rollback(ctx)

	// Lock the service row that wanted to be add and makee sure its active
	var active bool
	err = tx.QueryRow(ctx, "SELECT is_active FROM services WHERE id = $1 FOR UPDATE", serviceID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
		return m, ErrServiceNotFound
	}
	if err != nil {
		return m, err
	}


	// check if service already has maximum service mdia
	var count int
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM service_media WHERE service_id = $1", serviceID).Scan(&count); err != nil {
		return m, err
	}
	if count >= storage.MaxServiceMedia {
		return m, ErrMediaLimitReached
	}

	// insert the new media
	err = tx.QueryRow(ctx,
		`INSERT INTO service_media (service_id, object_key, media_type, content_type, size_bytes)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, service_id, object_key, media_type, content_type, size_bytes, created_at`,
		serviceID, objectKey, mediaType, contentType, sizeBytes,
	).Scan(&m.ID, &m.ServiceID, &m.ObjectKey, &m.MediaType, &m.ContentType, &m.SizeBytes, &m.CreatedAt)
	if err != nil {
		return m, err
	}

	if err := tx.Commit(ctx); err != nil {
		return m, err
	}
	return m, nil
}

// looking up one service_media item trusted object_key when refreshing an expired signed URL (used by the resolve endpoint)
func (r *CatalogRepository) GetServiceMediaByID(ctx context.Context, serviceID, mediaID int64) (ServiceMedia, error) {
	var m ServiceMedia
	err := r.DB.QueryRow(ctx, `
		SELECT m.id, m.service_id, m.object_key, m.media_type, m.content_type, m.size_bytes, m.created_at
		FROM service_media m
		JOIN services s ON s.id = m.service_id
		WHERE m.id = $1 AND m.service_id = $2 AND s.is_active = true
	`, mediaID, serviceID).Scan(&m.ID, &m.ServiceID, &m.ObjectKey, &m.MediaType, &m.ContentType, &m.SizeBytes, &m.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrMediaNotFound
	}
	return m, err
}

// DeleteServiceMedia deletes the DB record and returns the GCS object_key so the caller can remove it from the bucket.
func (r *CatalogRepository) DeleteServiceMedia(ctx context.Context, serviceID, mediaID int64) (string, error) {
	var objectKey string
	err := r.DB.QueryRow(ctx,
		"DELETE FROM service_media WHERE id = $1 AND service_id = $2 RETURNING object_key",
		mediaID, serviceID,
	).Scan(&objectKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMediaNotFound
	}
	return objectKey, err
}
