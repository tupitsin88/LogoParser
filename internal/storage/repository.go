package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/tupitsin88/LogsParser/internal/domain"
)

func CreateLog(ctx context.Context, db *sql.DB, sourcePath string) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `
		INSERT INTO logs (source_path, status)
		VALUES ($1, $2)
		RETURNING id;
	`, sourcePath, domain.LogStatusPending).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create log: %w", err)
	}
	return id, nil
}

func SaveParsedData(ctx context.Context, db *sql.DB, logID int64, nodes []domain.Node, ports []domain.Port, infos []domain.NodeInfo) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save parsed data: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := saveNodes(ctx, tx, logID, nodes); err != nil {
		return err
	}
	if err := savePorts(ctx, tx, logID, ports); err != nil {
		return err
	}
	if err := saveNodeInfos(ctx, tx, logID, infos); err != nil {
		return err
	}
	if err := markLogParsed(ctx, tx, logID, len(nodes), len(ports)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit parsed data: %w", err)
	}
	return nil
}

func MarkLogFailed(ctx context.Context, db *sql.DB, logID int64, message string) error {
	result, err := db.ExecContext(ctx, `
		UPDATE logs
		SET status = $2,
			error_message = $3,
			parsed_at = now()
		WHERE id = $1;
	`, logID, domain.LogStatusFailed, message)
	if err != nil {
		return fmt.Errorf("mark log failed: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check failed log update: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("log %d not found", logID)
	}
	return nil
}

func saveNodes(ctx context.Context, tx *sql.Tx, logID int64, nodes []domain.Node) error {
	for _, node := range nodes {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO nodes (
				log_id,
				node_guid,
				description,
				node_type,
				num_ports,
				system_image_guid,
				port_guid
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7);
		`, logID, node.GUID, node.Description, node.Type, node.NumPorts, node.SystemImageGUID, node.PortGUID)
		if err != nil {
			return fmt.Errorf("save node %s: %w", node.GUID, err)
		}
	}
	return nil
}

func savePorts(ctx context.Context, tx *sql.Tx, logID int64, ports []domain.Port) error {
	for _, port := range ports {
		rawFields, err := marshalRawFields(port.RawFields)
		if err != nil {
			return fmt.Errorf("encode raw fields for port %s:%d: %w", port.NodeGUID, port.Number, err)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO ports (
				log_id,
				node_guid,
				port_guid,
				port_num,
				state,
				physical_state,
				link_speed_active,
				link_width_active,
				raw_fields
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
		`, logID, port.NodeGUID, port.GUID, port.Number, port.State, port.PhysicalState, port.LinkSpeedActive, port.LinkWidthActive, rawFields)
		if err != nil {
			return fmt.Errorf("save port %s:%d: %w", port.NodeGUID, port.Number, err)
		}
	}
	return nil
}

func saveNodeInfos(ctx context.Context, tx *sql.Tx, logID int64, infos []domain.NodeInfo) error {
	for _, info := range infos {
		rawFields, err := marshalRawFields(info.RawFields)
		if err != nil {
			return fmt.Errorf("encode raw fields for node info %s: %w", info.NodeGUID, err)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO nodes_info (
				log_id,
				node_guid,
				serial_number,
				part_number,
				revision,
				product_name,
				endianness,
				enable_endianness_per_job,
				reproducibility_disable,
				raw_fields
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
		`, logID, info.NodeGUID, info.SerialNumber, info.PartNumber, info.Revision, info.ProductName, info.Endianness, info.EnableEndiannessPerJob, info.ReproducibilityDisable, rawFields)
		if err != nil {
			return fmt.Errorf("save node info %s: %w", info.NodeGUID, err)
		}
	}
	return nil
}

func markLogParsed(ctx context.Context, tx *sql.Tx, logID int64, nodesCount int, portsCount int) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE logs
		SET status = $2,
			nodes_count = $3,
			ports_count = $4,
			parsed_at = now(),
			error_message = ''
		WHERE id = $1;
	`, logID, domain.LogStatusParsed, nodesCount, portsCount)
	if err != nil {
		return fmt.Errorf("mark log parsed: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check parsed log update: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("log %d not found", logID)
	}

	return nil
}

func marshalRawFields(fields map[string]string) ([]byte, error) {
	if fields == nil {
		return json.Marshal(map[string]string{})
	}
	return json.Marshal(fields)
}
