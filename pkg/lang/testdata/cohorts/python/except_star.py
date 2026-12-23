def f(g):
    try:
        g()
    except* ValueError:
        pass
