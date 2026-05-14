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

func GetLog(ctx context.Context, db *sql.DB, logID int64) (domain.Log, error) {
	var log domain.Log
	var parsedAt sql.NullTime
	err := db.QueryRowContext(ctx, `
		SELECT id, source_path, status, error_message, nodes_count, ports_count, uploaded_at, parsed_at
		FROM logs
		WHERE id = $1;
	`, logID).Scan(&log.ID, &log.SourcePath, &log.Status, &log.ErrorMessage, &log.NodesCount, &log.PortsCount, &log.UploadedAt, &parsedAt)
	if err != nil {
		return domain.Log{}, fmt.Errorf("get log: %w", err)
	}
	if parsedAt.Valid {
		log.ParsedAt = &parsedAt.Time
	}
	return log, nil
}

func GetTopology(ctx context.Context, db *sql.DB, logID int64) (domain.Topology, error) {
	if _, err := GetLog(ctx, db, logID); err != nil {
		return domain.Topology{}, err
	}
	nodes, err := getNodesByLog(ctx, db, logID)
	if err != nil {
		return domain.Topology{}, err
	}
	ports, err := getPortsByLog(ctx, db, logID)
	if err != nil {
		return domain.Topology{}, err
	}
	infos, err := getNodeInfosByLog(ctx, db, logID)
	if err != nil {
		return domain.Topology{}, err
	}
	portsByNode := make(map[string][]domain.Port)
	for _, port := range ports {
		portsByNode[port.NodeGUID] = append(portsByNode[port.NodeGUID], port)
	}
	infosByNode := make(map[string]domain.NodeInfo)
	for _, info := range infos {
		infosByNode[info.NodeGUID] = info
	}
	topology := domain.Topology{LogID: logID}
	for _, node := range nodes {
		topologyNode := domain.TopologyNode{
			Node:  node,
			Ports: portsByNode[node.GUID],
		}
		if info, ok := infosByNode[node.GUID]; ok {
			infoCopy := info
			topologyNode.Info = &infoCopy
		}
		topology.Nodes = append(topology.Nodes, topologyNode)
	}
	return topology, nil
}

func GetNode(ctx context.Context, db *sql.DB, nodeGUID string) (domain.Node, error) {
	var node domain.Node
	err := db.QueryRowContext(ctx, `
		SELECT id, log_id, node_guid, description, node_type, num_ports, system_image_guid, port_guid
		FROM nodes
		WHERE node_guid = $1
		ORDER BY log_id DESC
		LIMIT 1;
	`, nodeGUID).Scan(&node.ID, &node.LogID, &node.GUID, &node.Description, &node.Type, &node.NumPorts, &node.SystemImageGUID, &node.PortGUID)
	if err != nil {
		return domain.Node{}, fmt.Errorf("get node: %w", err)
	}
	return node, nil
}

func GetPortsByNode(ctx context.Context, db *sql.DB, nodeGUID string) ([]domain.Port, error) {
	node, err := GetNode(ctx, db, nodeGUID)
	if err != nil {
		return nil, err
	}
	return getPortsByNode(ctx, db, node.LogID, nodeGUID)
}

func getNodesByLog(ctx context.Context, db *sql.DB, logID int64) ([]domain.Node, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, log_id, node_guid, description, node_type, num_ports, system_image_guid, port_guid
		FROM nodes
		WHERE log_id = $1
		ORDER BY id;
	`, logID)
	if err != nil {
		return nil, fmt.Errorf("get nodes: %w", err)
	}
	defer rows.Close()
	var nodes []domain.Node
	for rows.Next() {
		var node domain.Node
		if err := rows.Scan(&node.ID, &node.LogID, &node.GUID, &node.Description, &node.Type, &node.NumPorts, &node.SystemImageGUID, &node.PortGUID); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read nodes: %w", err)
	}
	return nodes, nil
}

func getPortsByLog(ctx context.Context, db *sql.DB, logID int64) ([]domain.Port, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, log_id, node_guid, port_guid, port_num, state, physical_state, link_speed_active, link_width_active, raw_fields
		FROM ports
		WHERE log_id = $1
		ORDER BY node_guid, port_num;
	`, logID)
	if err != nil {
		return nil, fmt.Errorf("get ports: %w", err)
	}
	defer rows.Close()
	return scanPorts(rows)
}

func getPortsByNode(ctx context.Context, db *sql.DB, logID int64, nodeGUID string) ([]domain.Port, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, log_id, node_guid, port_guid, port_num, state, physical_state, link_speed_active, link_width_active, raw_fields
		FROM ports
		WHERE log_id = $1 AND node_guid = $2
		ORDER BY port_num;
	`, logID, nodeGUID)
	if err != nil {
		return nil, fmt.Errorf("get ports: %w", err)
	}
	defer rows.Close()
	return scanPorts(rows)
}

func scanPorts(rows *sql.Rows) ([]domain.Port, error) {
	var ports []domain.Port
	for rows.Next() {
		var port domain.Port
		var rawFields []byte
		if err := rows.Scan(&port.ID, &port.LogID, &port.NodeGUID, &port.GUID, &port.Number, &port.State, &port.PhysicalState, &port.LinkSpeedActive, &port.LinkWidthActive, &rawFields); err != nil {
			return nil, fmt.Errorf("scan port: %w", err)
		}
		if err := unmarshalRawFields(rawFields, &port.RawFields); err != nil {
			return nil, fmt.Errorf("decode port raw fields: %w", err)
		}
		ports = append(ports, port)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read ports: %w", err)
	}
	return ports, nil
}

func getNodeInfosByLog(ctx context.Context, db *sql.DB, logID int64) ([]domain.NodeInfo, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, log_id, node_guid, serial_number, part_number, revision, product_name, endianness, enable_endianness_per_job, reproducibility_disable, raw_fields
		FROM nodes_info
		WHERE log_id = $1;
	`, logID)
	if err != nil {
		return nil, fmt.Errorf("get node infos: %w", err)
	}
	defer rows.Close()
	var infos []domain.NodeInfo
	for rows.Next() {
		var info domain.NodeInfo
		var endianness sql.NullInt64
		var enableEndiannessPerJob sql.NullInt64
		var reproducibilityDisable sql.NullInt64
		var rawFields []byte
		if err := rows.Scan(&info.ID, &info.LogID, &info.NodeGUID, &info.SerialNumber, &info.PartNumber, &info.Revision, &info.ProductName, &endianness, &enableEndiannessPerJob, &reproducibilityDisable, &rawFields); err != nil {
			return nil, fmt.Errorf("scan node info: %w", err)
		}
		info.Endianness = nullableInt(endianness)
		info.EnableEndiannessPerJob = nullableInt(enableEndiannessPerJob)
		info.ReproducibilityDisable = nullableInt(reproducibilityDisable)
		if err := unmarshalRawFields(rawFields, &info.RawFields); err != nil {
			return nil, fmt.Errorf("decode node info raw fields: %w", err)
		}
		infos = append(infos, info)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read node infos: %w", err)
	}
	return infos, nil
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int64)
	return &result
}

func unmarshalRawFields(data []byte, target *map[string]string) error {
	if len(data) == 0 {
		*target = map[string]string{}
		return nil
	}
	return json.Unmarshal(data, target)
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
