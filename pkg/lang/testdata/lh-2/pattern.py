def dispatch(event):
    match event:
        case {"name": str(label)} if label:
            return label
        case _:
            return None
