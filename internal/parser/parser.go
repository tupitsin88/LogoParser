package parser

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tupitsin88/LogsParser/internal/domain"
)

const (
	dbCSVFile     = "ibdiagnet2.db_csv"
	sharpInfoFile = "ibdiagnet2.sharp_an_info"
)

type Result struct {
	Nodes     []domain.Node
	Ports     []domain.Port
	NodeInfos []domain.NodeInfo
}

func ParsePath(ctx context.Context, path string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Result{}, fmt.Errorf("check log path: %w", err)
	}
	if info.IsDir() {
		return ParseDir(ctx, path)
	}
	if !isSupportedArchive(path) {
		return Result{}, fmt.Errorf("unsupported log path %s: want directory or archive", filepath.Base(path))
	}
	tempDir, err := os.MkdirTemp("", "logsparser-archive-*")
	if err != nil {
		return Result{}, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)
	if err := extractArchive(ctx, path, tempDir); err != nil {
		return Result{}, err
	}
	logDir, err := findLogDir(tempDir)
	if err != nil {
		return Result{}, err
	}
	return ParseDir(ctx, logDir)
}

func ParseDir(ctx context.Context, dir string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	sections, err := readSections(filepath.Join(dir, dbCSVFile))
	if err != nil {
		return Result{}, err
	}
	nodes, err := parseNodes(sections["NODES"])
	if err != nil {
		return Result{}, err
	}
	ports, err := parsePorts(sections["PORTS"])
	if err != nil {
		return Result{}, err
	}
	infos, err := parseSystemInfo(sections["SYSTEM_GENERAL_INFORMATION"])
	if err != nil {
		return Result{}, err
	}

	sharpInfo, err := parseSharpInfo(filepath.Join(dir, sharpInfoFile))
	if err != nil && !os.IsNotExist(err) {
		return Result{}, err
	}
	infos = mergeSharpInfo(infos, sharpInfo)
	return Result{
		Nodes:     nodes,
		Ports:     ports,
		NodeInfos: infos,
	}, nil
}

func isSupportedArchive(path string) bool {
	path = strings.ToLower(path)
	return strings.HasSuffix(path, ".zip") || strings.HasSuffix(path, ".tar") || strings.HasSuffix(path, ".tar.gz") || strings.HasSuffix(path, ".tgz")
}

func extractArchive(ctx context.Context, path string, dest string) error {
	lowerPath := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lowerPath, ".zip"):
		return extractZip(ctx, path, dest)
	case strings.HasSuffix(lowerPath, ".tar"):
		return extractTar(ctx, path, dest, false)
	case strings.HasSuffix(lowerPath, ".tar.gz") || strings.HasSuffix(lowerPath, ".tgz"):
		return extractTar(ctx, path, dest, true)
	default:
		return fmt.Errorf("unsupported archive format: %s", filepath.Base(path))
	}
}

func extractZip(ctx context.Context, path string, dest string) error {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := archiveTarget(dest, file.Name)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return fmt.Errorf("create archive dir: %w", err)
			}
			continue
		}
		source, err := file.Open()
		if err != nil {
			return fmt.Errorf("open zip file %s: %w", file.Name, err)
		}
		err = writeArchiveFile(target, file.Mode(), source)
		source.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractTar(ctx context.Context, path string, dest string, gzipped bool) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open tar archive: %w", err)
	}
	defer file.Close()
	var source io.Reader = file
	if gzipped {
		gzipReader, err := gzip.NewReader(file)
		if err != nil {
			return fmt.Errorf("open gzip archive: %w", err)
		}
		defer gzipReader.Close()
		source = gzipReader
	}
	reader := tar.NewReader(source)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}
		target, err := archiveTarget(dest, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return fmt.Errorf("create archive dir: %w", err)
			}
		case tar.TypeReg:
			if err := writeArchiveFile(target, os.FileMode(header.Mode), reader); err != nil {
				return err
			}
		}
	}
	return nil
}

func archiveTarget(dest string, name string) (string, error) {
	cleanName := filepath.Clean(name)
	if cleanName == "." || filepath.IsAbs(cleanName) || cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("bad archive path: %s", name)
	}
	target := filepath.Join(dest, cleanName)
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("bad archive path: %s", name)
	}
	return target, nil
}

func writeArchiveFile(target string, mode fs.FileMode, source io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("create archive file dir: %w", err)
	}
	perm := mode.Perm()
	if perm == 0 {
		perm = 0644
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("create archive file: %w", err)
	}
	defer file.Close()
	if _, err := io.Copy(file, source); err != nil {
		return fmt.Errorf("write archive file: %w", err)
	}
	return nil
}

func findLogDir(root string) (string, error) {
	var result string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if result != "" || entry.IsDir() || entry.Name() != dbCSVFile {
			return nil
		}
		result = filepath.Dir(path)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("find log files: %w", err)
	}
	if result == "" {
		return "", fmt.Errorf("archive has no %s", dbCSVFile)
	}
	return result, nil
}

func readSections(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read db csv: %w", err)
	}
	sections := make(map[string][]string)
	var current string
	for lineNumber, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "START_") {
			if current != "" {
				return nil, fmt.Errorf("section %s is not closed before line %d", current, lineNumber+1)
			}
			current = strings.TrimPrefix(line, "START_")
			sections[current] = nil
			continue
		}
		if strings.HasPrefix(line, "END_") {
			endName := strings.TrimPrefix(line, "END_")
			if current == "" || current != endName {
				return nil, fmt.Errorf("unexpected section end %q at line %d", line, lineNumber+1)
			}
			current = ""
			continue
		}
		if current == "" {
			return nil, fmt.Errorf("line outside section at line %d", lineNumber+1)
		}
		sections[current] = append(sections[current], line)
	}
	if current != "" {
		return nil, fmt.Errorf("section %s is not closed", current)
	}
	return sections, nil
}

func parseNodes(lines []string) ([]domain.Node, error) {
	rows, err := readCSVSection("NODES", lines)
	if err != nil {
		return nil, err
	}
	var nodes []domain.Node
	for _, row := range rows {
		numPorts, err := atoi(row["NumPorts"])
		if err != nil {
			return nil, fmt.Errorf("parse node num ports: %w", err)
		}
		nodeType, err := atoi(row["NodeType"])
		if err != nil {
			return nil, fmt.Errorf("parse node type: %w", err)
		}
		nodes = append(nodes, domain.Node{
			GUID:            row["NodeGUID"],
			Description:     row["NodeDesc"],
			Type:            domain.NodeType(nodeType),
			NumPorts:        numPorts,
			SystemImageGUID: row["SystemImageGUID"],
			PortGUID:        row["PortGUID"],
		})
	}
	return nodes, nil
}

func parsePorts(lines []string) ([]domain.Port, error) {
	rows, err := readCSVSection("PORTS", lines)
	if err != nil {
		return nil, err
	}
	var ports []domain.Port
	for _, row := range rows {
		portNum, err := atoi(row["PortNum"])
		if err != nil {
			return nil, fmt.Errorf("parse port num: %w", err)
		}
		ports = append(ports, domain.Port{
			NodeGUID:        row["NodeGuid"],
			GUID:            row["PortGuid"],
			Number:          portNum,
			State:           row["PortState"],
			PhysicalState:   row["PortPhyState"],
			LinkSpeedActive: row["LinkSpeedActv"],
			LinkWidthActive: row["LinkWidthActv"],
			RawFields:       row,
		})
	}
	return ports, nil
}

func parseSystemInfo(lines []string) ([]domain.NodeInfo, error) {
	rows, err := readCSVSection("SYSTEM_GENERAL_INFORMATION", lines)
	if err != nil {
		return nil, err
	}
	var infos []domain.NodeInfo
	for _, row := range rows {
		infos = append(infos, domain.NodeInfo{
			NodeGUID:     row["NodeGuid"],
			SerialNumber: row["SerialNumber"],
			PartNumber:   row["PartNumber"],
			Revision:     row["Revision"],
			ProductName:  row["ProductName"],
			RawFields:    row,
		})
	}
	return infos, nil
}

func readCSVSection(name string, lines []string) ([]map[string]string, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("section %s not found", name)
	}
	reader := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read csv section %s: %w", name, err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("section %s is empty", name)
	}
	header := records[0]
	if err := checkRequiredColumns(name, header); err != nil {
		return nil, err
	}
	var rows []map[string]string
	for i, record := range records[1:] {
		if len(record) != len(header) {
			return nil, fmt.Errorf("section %s row %d has %d fields, want %d", name, i+2, len(record), len(header))
		}
		row := make(map[string]string, len(header))
		for j, key := range header {
			row[key] = record[j]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func checkRequiredColumns(section string, header []string) error {
	requiredColumns := map[string][]string{
		"NODES":                      {"NodeDesc", "NumPorts", "NodeType", "SystemImageGUID", "NodeGUID", "PortGUID"},
		"PORTS":                      {"NodeGuid", "PortGuid", "PortNum", "LinkWidthActv", "LinkSpeedActv", "PortPhyState", "PortState"},
		"SYSTEM_GENERAL_INFORMATION": {"NodeGuid", "SerialNumber", "PartNumber", "Revision", "ProductName"},
	}
	required, ok := requiredColumns[section]
	if !ok {
		return nil
	}
	columns := make(map[string]bool, len(header))
	for _, column := range header {
		columns[column] = true
	}
	for _, column := range required {
		if !columns[column] {
			return fmt.Errorf("section %s has no required column %s", section, column)
		}
	}
	return nil
}

func parseSharpInfo(path string) (map[string]sharpInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]sharpInfo)
	var currentGUID string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "SW_GUID=") {
			currentGUID = normalizeGUID(strings.TrimPrefix(line, "SW_GUID="))
			result[currentGUID] = sharpInfo{}
			continue
		}
		if currentGUID == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value, err := atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			return nil, fmt.Errorf("parse sharp value %s: %w", key, err)
		}
		info := result[currentGUID]
		switch key {
		case "endianness":
			info.Endianness = intPtr(value)
		case "enable_endianness_per_job":
			info.EnableEndiannessPerJob = intPtr(value)
		case "reproducibility_disable":
			info.ReproducibilityDisable = intPtr(value)
		}
		result[currentGUID] = info
	}
	return result, nil
}

func mergeSharpInfo(infos []domain.NodeInfo, sharpInfos map[string]sharpInfo) []domain.NodeInfo {
	indexes := make(map[string]int, len(infos))
	for i := range infos {
		indexes[infos[i].NodeGUID] = i
	}
	for guid, sharp := range sharpInfos {
		index, ok := indexes[guid]
		if !ok {
			continue
		}
		infos[index].Endianness = sharp.Endianness
		infos[index].EnableEndiannessPerJob = sharp.EnableEndiannessPerJob
		infos[index].ReproducibilityDisable = sharp.ReproducibilityDisable
	}
	return infos
}

type sharpInfo struct {
	Endianness             *int
	EnableEndiannessPerJob *int
	ReproducibilityDisable *int
}

func normalizeGUID(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "0x") {
		return value
	}
	return "0x" + value
}

func atoi(value string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(value))
}

func intPtr(value int) *int {
	return &value
}
