<script setup>
// A button that opens a small menu, drawn in the theme: exclusive choices (the language; the theme and its
// surface) or actions (the account). The menu is a popover: it lies in the top layer, above any dialog; a click outside or Esc closes it
// and the browser gives the focus back to the button. Classes given to the component go to the button.
import { ref, useId } from 'vue'
import { Check } from 'lucide-vue-next'

defineOptions({ inheritAttrs: false })
// groups: [{ label, head, value, set, items: [{ id, name, swatch, icon, run }] }] — a group is a radio group whose
// set(id) takes the choice, except for the items that have run(): those are actions, with their icon. swatch: true
// draws the colours of the theme with that id before its name; head: false leaves a group without its title
const props = defineProps({ label: String, groups: Array })
const id = useId()
const btn = ref(null)
const menu = ref(null)
const open = ref(false)

// the button says the current choices in its tooltip, not on its face
const current = () =>
  props.groups
    .map((g) => g.items.find((it) => it.id === g.value)?.name)
    .filter(Boolean)
    .join(', ')
const options = () => [...menu.value.querySelectorAll('[role^=menuitem]')]

// under the button, on the side of the window that has the room
// shortcut: placed once on opening, follows no scroll or resize; anchor positioning when every browser has it
function place(e) {
  if (e.newState !== 'open') return
  const r = btn.value.getBoundingClientRect()
  const toRight = r.left + r.width / 2 < innerWidth / 2
  Object.assign(menu.value.style, {
    top: `${r.bottom + 4}px`,
    left: toRight ? `${r.left}px` : 'auto',
    right: toRight ? 'auto' : `${innerWidth - r.right}px`,
    maxHeight: `${innerHeight - r.bottom - 12}px`,
  })
}
const focusCurrent = () => (options().find((o) => o.getAttribute('aria-checked') === 'true') || options()[0])?.focus()
function toggled(e) {
  open.value = e.newState === 'open'
  if (open.value && !menu.value.contains(document.activeElement)) focusCurrent()
}
// ArrowDown on the button opens the menu, as a click does
function down() {
  if (!menu.value.matches(':popover-open')) menu.value.showPopover()
  focusCurrent()
}
function move(to) {
  const o = options()
  const i = o.indexOf(document.activeElement)
  o[to === 'first' ? 0 : to === 'last' ? o.length - 1 : (i + to + o.length) % o.length].focus()
}
function pick(group, it) {
  menu.value.hidePopover()
  btn.value.focus()
  if (it.run) it.run()
  else group.set(it.id)
}
</script>

<template>
  <button
    ref="btn"
    type="button"
    v-bind="$attrs"
    :popovertarget="id"
    aria-haspopup="menu"
    :aria-expanded="open"
    :aria-controls="id"
    :aria-label="label"
    :title="current() ? `${label}: ${current()}` : label"
    @keydown.down.prevent="down"
  >
    <slot />
  </button>
  <div
    :id="id"
    ref="menu"
    popover
    class="menu"
    role="menu"
    :aria-label="label"
    @beforetoggle="place"
    @toggle="toggled"
    @keydown.down.prevent="move(1)"
    @keydown.up.prevent="move(-1)"
    @keydown.home.prevent="move('first')"
    @keydown.end.prevent="move('last')"
    @keydown.tab="menu.hidePopover()"
  >
    <div v-for="g in groups" :key="g.label" role="group" :aria-label="g.label">
      <div v-if="g.head ?? groups.length > 1" class="menu-head" aria-hidden="true">{{ g.label }}</div>
      <button
        v-for="it in g.items"
        :key="it.id"
        type="button"
        :role="it.run ? 'menuitem' : 'menuitemradio'"
        :aria-checked="it.run ? undefined : it.id === g.value"
        tabindex="-1"
        @click="pick(g, it)"
      >
        <component :is="it.run ? it.icon : Check" size="1.07rem" class="tick" aria-hidden="true" />
        <i v-if="it.swatch" class="swatch" :data-theme="it.id" aria-hidden="true" />
        {{ it.name }}
      </button>
    </div>
  </div>
</template>
