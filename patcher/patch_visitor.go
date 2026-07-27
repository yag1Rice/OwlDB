package patcher

import (
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
	"log/slog"
	"strconv"
	"strings"
)

// patchVisitor implements the Visitor interface to perform a patch operation.
// It traverses the JSON structure and rebuilds it with the required modification.
type patchVisitor struct {
	op         operationType      // op is the operation to perform
	pathTokens []string           // pathTokens is the path tokens to traverse
	value      jsondata.JSONValue // The value to add or remove
	depth      int                // depth is the current depth of the traversal
}

// newPatchVisitor creates a new patch visitor, given a patch struct and the value to be added/removed
func newPatchVisitor(op patch, value jsondata.JSONValue) (*patchVisitor, error) {
	switch op.Op {
	case opObjectAdd, opArrayAdd, opArrayRemove:
		// ok
	default:
		err := fmt.Errorf("unsupported op type for path parsing: %s", op.Op)
		slog.Error(err.Error())
		return nil, err
	}

	tokens, err := parsePath(op)
	if err != nil {
		err = fmt.Errorf("error while parsing path: %w", err)
		slog.Error(err.Error())
		return nil, err
	}

	return &patchVisitor{
		op:         op.Op,
		pathTokens: tokens,
		value:      value,
	}, nil
}

// Map traverses a JSON object using the current path token. If it's the
// target node, it applies the patch; otherwise, it continues traversal.
func (p *patchVisitor) Map(m map[string]jsondata.JSONValue) (jsondata.JSONValue, error) {
	if p.depth == len(p.pathTokens) {
		err := fmt.Errorf("operation %v cannot be applied to an object", p.op)
		slog.Error(err.Error())
		return jsondata.JSONValue{}, err
	}

	token := p.pathTokens[p.depth]
	var err error

	var newValue jsondata.JSONValue
	if p.depth == len(p.pathTokens)-1 {
		// terminal element
		target, ok := m[token]
		if !ok && p.op != opObjectAdd {
			err = fmt.Errorf("path not found: /%s", strings.Join(p.pathTokens, "/"))
			slog.Error(err.Error())
			return jsondata.JSONValue{}, err
		}

		newValue, err = p.applyMapOperation(target, m)
		if err != nil {
			err = fmt.Errorf("applyMapOperation failed: %w", err)
			slog.Error(err.Error())
			return jsondata.JSONValue{}, err
		}
	} else {
		// continue traversal
		child, ok := m[token]
		if !ok {
			err = fmt.Errorf("path not found: /%s", strings.Join(p.pathTokens[:p.depth+1], "/"))
			slog.Error(err.Error())
			return jsondata.JSONValue{}, err
		}

		p.depth++
		newValue, err = jsondata.Accept(child, p)
		if err != nil {
			slog.Error(err.Error())
			return jsondata.JSONValue{}, err
		}
	}

	// rebuild the map with the (potentially) modified child.
	newMap := make(map[string]jsondata.JSONValue, len(m))
	for k, v := range m {
		newMap[k] = v
	}
	newMap[token] = newValue
	return jsondata.NewJSONValue(newMap)
}

// Slice accesses an array element using the current path token as an index.
// If it's the target, it applies the patch; otherwise, it continues traversal.
func (p *patchVisitor) Slice(s []jsondata.JSONValue) (jsondata.JSONValue, error) {
	if p.depth == len(p.pathTokens) {
		newSlice, err := p.applySliceOperation(s)
		if err != nil {
			err = fmt.Errorf("applySliceOperation failed: %w", err)
			slog.Error(err.Error())
			return jsondata.JSONValue{}, err
		}
		return newSlice, nil
	}

	token := p.pathTokens[p.depth]
	idx, err := strconv.Atoi(token)
	if err != nil {
		err = fmt.Errorf("invalid array index '%s' in path", token)
		slog.Error(err.Error())
		return jsondata.JSONValue{}, err
	}

	idx -= 1 // jsonpointer is 1-indexed
	if idx < 0 || idx >= len(s) {
		err = fmt.Errorf("array index %d out of bounds", idx+1)
		slog.Error(err.Error())
		return jsondata.JSONValue{}, err
	}

	p.depth++
	newElement, err := jsondata.Accept(s[idx], p)
	if err != nil {
		slog.Error(err.Error())
		return jsondata.JSONValue{}, err
	}

	// rebuild the slice with the new, potentially modified, element
	newSlice := make([]jsondata.JSONValue, len(s))
	copy(newSlice, s)
	newSlice[idx] = newElement
	return jsondata.NewJSONValue(newSlice)
}

// Bool handles visiting a boolean value by delegating to the shared terminal logic.
func (p *patchVisitor) Bool(_ bool) (jsondata.JSONValue, error) { return p.handleTerminal() }

// Float64 handles visiting a numeric value by delegating to the shared terminal logic.
func (p *patchVisitor) Float64(_ float64) (jsondata.JSONValue, error) { return p.handleTerminal() }

// String handles visiting a string value by delegating to the shared terminal logic.
func (p *patchVisitor) String(_ string) (jsondata.JSONValue, error) { return p.handleTerminal() }

// Null handles visiting a null value by delegating to the shared terminal logic.
func (p *patchVisitor) Null() (jsondata.JSONValue, error) { return p.handleTerminal() }

// handleTerminal provides the logic for terminal JSON types (string, number, bool, null).
// It returns an error if the patch path tries to traverse through a terminal value as if it were a container (object or array).
func (p *patchVisitor) handleTerminal() (jsondata.JSONValue, error) {
	if p.depth < len(p.pathTokens)-1 {
		err := fmt.Errorf("path traverses a non-container value")
		slog.Error(err.Error())
		return jsondata.JSONValue{}, err
	}

	// if this is the target node, the operation is invalid for a terminal type.
	err := fmt.Errorf("operation cannot be applied to a terminal value")
	slog.Error(err.Error())
	return jsondata.JSONValue{}, err
}

// applyMapOperation performs the final modification on the target
// This method should be called by Map on the last iteration over pathTokens
func (p *patchVisitor) applyMapOperation(target jsondata.JSONValue, parent map[string]jsondata.JSONValue) (jsondata.JSONValue, error) {
	switch p.op {
	case opObjectAdd:
		finalToken := p.pathTokens[len(p.pathTokens)-1]
		if _, exists := parent[finalToken]; !exists {
			// Because the parent map passed to the visitor is a copy, we can't modify it.
			// The Map method is responsible for rebuilding its map.
			// This function just returns what the new value should be.
			return p.value, nil
		}
		// if exists, do nothing
		return target, nil
	case opArrayAdd, opArrayRemove:
		p.depth++
		return jsondata.Accept(target, p)
	}

	slog.Error(fmt.Sprintf("unknown operation %v", p.op))
	return jsondata.JSONValue{}, fmt.Errorf("unknown operation %v", p.op)
}

// applySliceOperation performs the final modification on the target
// This method should be called by Slice on the last iteration over pathTokens
func (p *patchVisitor) applySliceOperation(target []jsondata.JSONValue) (jsondata.JSONValue, error) {
	switch p.op {
	case opArrayAdd:
		for _, elem := range target {
			if elem.Equal(p.value) {
				return jsondata.NewJSONValue(target) // key already exists, return original slice.
			}
		}

		// key does not already exist, so append and return
		newSlice := append(target, p.value)
		return jsondata.NewJSONValue(newSlice)
	case opArrayRemove:
		for i, elem := range target {
			if elem.Equal(p.value) {
				newSlice := append(target[:i], target[i+1:]...)
				return jsondata.NewJSONValue(newSlice)
			}
		}

		return jsondata.NewJSONValue(target) // key not found
	default:
		slog.Error(fmt.Sprintf("operation %s cannot be applied to an array target", p.op))
		return jsondata.JSONValue{}, fmt.Errorf("operation %s cannot be applied to an array target", p.op)
	}
}

// parsePath parses the path of the patch and returns the tokens to traverse
func parsePath(p patch) (tokens []string, err error) {
	path := p.Path
	if !strings.HasPrefix(path, "/") {
		if path == "" && p.Op != opObjectAdd {
			return []string{}, nil
		} else {
			slog.Error(fmt.Sprintf("invalid JSON Pointer for this operation: %q", path))
			return nil, fmt.Errorf("invalid JSON Pointer for this operation: %q", path)
		}
	}

	rawTokens := strings.Split(path[1:], "/")
	pathDecoder := strings.NewReplacer("~1", "/", "~0", "~")
	tokens = make([]string, len(rawTokens))
	for i, token := range rawTokens {
		tokens[i] = pathDecoder.Replace(token)
	}

	return tokens, nil
}
