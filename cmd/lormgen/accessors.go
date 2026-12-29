package main

import (
	"fmt"
	"go/types"
	"strings"

	"github.com/yvvlee/lorm"
	"golang.org/x/tools/go/packages"
)

// Use package identity so unrelated generic types named Field retain their semantics.
func namedType(t types.Type, path, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == path && n.Obj().Name() == name
}

func nullableValue(t types.Type) (types.Type, bool) {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return p.Elem(), true
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "database/sql" || !strings.HasPrefix(n.Obj().Name(), "Null") {
		return t, false
	}
	// All database/sql Null variants store the concrete value first.
	return n.Underlying().(*types.Struct).Field(0).Type(), true
}

func configureField(pkg *packages.Package, file *lorm.FileDescriptor, f *lorm.FieldDescriptor, t types.Type) error {
	if t == nil || t == types.Typ[types.Invalid] {
		return fmt.Errorf("cannot resolve field type %s", f.Type)
	}
	qualify := func(p *types.Package) string { return embeddedTypeQualifier(pkg, file, p) }
	value, nullable := nullableValue(t)
	if namedType(value, lormPackage, "Field") && nullable {
		return fmt.Errorf("use Field[T] directly instead of %s", f.Type)
	}
	if namedType(t, lormPackage, "Field") {
		f.TriState = true
		value = types.Unalias(t).(*types.Named).TypeArgs().At(0)
		if err := validateFieldValue(f, value); err != nil {
			return err
		}
		t = value
		nullable = true
	}
	f.Nullable = nullable
	f.SetterType = types.TypeString(t, qualify)
	f.Operators = operatorsFor(value, f.IsJSON())
	if len(f.Operators) > 2 {
		f.OperandType = types.TypeString(value, qualify)
	}
	return nil
}

func validateFieldValue(f *lorm.FieldDescriptor, v types.Type) error {
	if f.Flag&^lorm.FlagJson != 0 {
		return fmt.Errorf("Field cannot be a primary key or managed column")
	}
	if _, nullable := nullableValue(v); nullable || namedType(v, lormPackage, "Field") {
		return fmt.Errorf("Field cannot wrap nullable type %s", v)
	}
	if isRawBytesType(v) {
		return fmt.Errorf("sql.RawBytes borrows driver memory; use []byte instead")
	}
	return nil
}

func operatorsFor(t types.Type, json bool) []string {
	ops := []string{"IsNull", "IsNotNull"}
	if json {
		return ops
	}
	basic, _ := t.Underlying().(*types.Basic)
	var info types.BasicInfo
	if basic != nil {
		info = basic.Info()
	}
	ordered := info&(types.IsInteger|types.IsFloat|types.IsString) != 0 || namedType(t, "time", "Time")
	if !ordered && info&types.IsBoolean == 0 {
		return ops
	}
	ops = append(ops, "Eq", "NotEq", "In", "NotIn")
	if ordered {
		ops = append(ops, "Gt", "Gte", "Lt", "Lte", "Between")
	}
	if info&types.IsString != 0 {
		ops = append(ops, "Like", "NotLike")
	}
	return ops
}

func accessorNames(f *lorm.FieldDescriptor, table bool) []string {
	names := []string{f.Name}
	for _, op := range f.Operators {
		names = append(names, f.Name+op)
	}
	if !table {
		return names
	}
	names = append(names, "Set"+f.Name)
	if f.Nullable {
		names = append(names, "Set"+f.Name+"Null")
	}
	return names
}

func registerAccessors(model *lorm.ModelDescriptor, field *lorm.FieldDescriptor, seen map[string]string) error {
	for _, name := range accessorNames(field, model.TableName != "") {
		if previous, ok := seen[name]; ok {
			return fmt.Errorf("model %s fields %s and %s generate the same column accessor lormFields_%s.%s", model.Name, previous, field.FullName, model.Name, name)
		}
		seen[name] = field.FullName
	}
	return nil
}

type renderData struct {
	*lorm.FileDescriptor
	Builder       string
	ImportBuilder bool
}

// Keep the generated import out of serialized model metadata.
func templateData(file *lorm.FileDescriptor) renderData {
	data := renderData{
		FileDescriptor: file,
		Builder:        "_lorm_builder",
		ImportBuilder:  true,
	}
	for _, imp := range file.Imports {
		if imp.Path != `"github.com/yvvlee/lorm/builder"` {
			continue
		}
		data.ImportBuilder = false
		data.Builder = imp.Alias
		if data.Builder == "" {
			data.Builder = "builder"
		}
	}
	return data
}
