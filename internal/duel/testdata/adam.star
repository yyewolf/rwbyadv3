def on_damaged(ctx, hit):
    ctx.state.taken += hit.amount * 6 // 10

def semblance(ctx):
    ctx.damage(ctx.foe, ctx.state.taken, pierce_aura=True)
    ctx.state.taken = 0
