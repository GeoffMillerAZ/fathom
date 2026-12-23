π = "π"
π2 = rf"\{π}" f'\N{EM DASH} {π:{π}}' if False else None
s = f"""{
    π  # π
    + len({k: v for k, v in {}.items()}) != 0
}
"""
match s:
    case _ if (lambda: s)():
        print(f"{ s = :{'>'}10}", \
              f'{'x'.upper()}')
