# Prints what Godot says each text scene and resource of a project loads.
# Run: godot --headless --path PROJECT --script oracle.gd -- OUT.json
# Every variable is typed: a project may treat an untyped one as an error.
extends SceneTree

func _init() -> void:
	var out: Dictionary = {}
	_walk("res://", out)
	var f: FileAccess = FileAccess.open(OS.get_cmdline_user_args()[0], FileAccess.WRITE)
	f.store_string(JSON.stringify(out, "", true))
	f.close()
	quit()

func _walk(dir: String, out: Dictionary) -> void:
	var d: DirAccess = DirAccess.open(dir)
	for sub: String in d.get_directories():
		var next: String = dir.path_join(sub)
		if not sub.begins_with(".") and not FileAccess.file_exists(next.path_join("project.godot")):
			_walk(next, out)
	for entry: String in d.get_files():
		if entry.get_extension() == "tscn" or entry.get_extension() == "tres":
			var file: String = dir.path_join(entry)
			var deps: Array[String] = []
			for dep: String in ResourceLoader.get_dependencies(file):
				deps.append(_loaded(dep))
			out[file.trim_prefix("res://")] = deps

# A dependency is "uid::type::path" or a path. Godot loads the path its uid
# cache holds and falls back to the written one.
func _loaded(dep: String) -> String:
	var parts: PackedStringArray = dep.split("::")
	if parts[0].begins_with("uid://"):
		var id: int = ResourceUID.text_to_id(parts[0])
		if ResourceUID.has_id(id):
			return ResourceUID.get_id_path(id)
		return parts[parts.size() - 1]
	return parts[0]
