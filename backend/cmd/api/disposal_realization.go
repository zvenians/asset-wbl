package apiapp

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var errRealizationEvidence = errors.New("Bukti realisasi belum memenuhi syarat metode yang dipilih.")

func pinRealizationEvidence(ctx context.Context, tx pgx.Tx, request, asset, event, method string, versions []string) error {
	if len(versions) == 0 || len(versions) > 12 {
		return errRealizationEvidence
	}
	for _, version := range versions {
		if !disposalUUID.MatchString(version) {
			return errRealizationEvidence
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO disposal_approval_documents(event_id,document_id,version_id,evidence_category)
 SELECT $1,d.id,v.id,d.category FROM document_versions v JOIN documents d ON d.id=v.document_id
 JOIN asset_documents ad ON ad.document_id=d.id AND ad.asset_id=$2
 WHERE v.id=ANY($3::uuid[]) AND v.version_no=(SELECT max(other.version_no) FROM document_versions other WHERE other.document_id=d.id)`, event, asset, versions)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(versions) {
		return errRealizationEvidence
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT r.required_categories <@ ARRAY(SELECT evidence_category FROM disposal_approval_documents WHERE event_id=$2)
 AND (NOT r.requires_photo OR EXISTS(SELECT 1 FROM disposal_photos WHERE request_id=$1 AND purpose='realization'))
 AND (d.reason<>'hilang' OR (d.report_id IS NOT NULL AND EXISTS(SELECT 1 FROM disposal_request_documents WHERE request_id=$1 AND evidence_category='berita_acara_kehilangan')))
 FROM disposal_realization_rules r CROSS JOIN disposal_requests d WHERE r.method=$3 AND d.id=$1`, request, event, method).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return errRealizationEvidence
	}
	if err != nil {
		return err
	}
	if !allowed {
		return errRealizationEvidence
	}
	return nil
}
