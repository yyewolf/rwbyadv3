def on_turn_start(ctx):
    if ctx.roll(50):
        ctx.log("heads " + str(ctx.randint(1, 6)))
    else:
        ctx.log("tails")
