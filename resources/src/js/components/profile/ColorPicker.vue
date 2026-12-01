<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { validHex } from '@/appearance/canvas'
import { t } from '@/i18n'

const props = defineProps<{
  label: string
  modelValue: string
  fallback: string
  pickerLabel?: string
  placeholder?: string
  part?: string
  owner?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const id = useId()
const recent = ref<string[]>([])
const common = ['#245EAB', '#365263', '#176842', '#7040A2', '#353940', '#FFFFFF']
const key = computed(() => 'goadmin.color-history.' + encodeURIComponent(props.owner || 'local'))

function readRecent() {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(key.value) || '[]')
    recent.value = Array.isArray(stored) ? stored.filter(validHex).slice(0, 6) : []
  } catch {
    recent.value = []
  }
}
watch(key, readRecent, { immediate: true })
function remember(color: string) {
  if (!validHex(color)) return
  readRecent()
  const hex = color.toUpperCase()
  recent.value = [hex, ...recent.value.filter((item) => item !== hex)].slice(0, 6)
  try {
    localStorage.setItem(key.value, JSON.stringify(recent.value))
  } catch {
    // Storage is optional in private or restricted browsing contexts.
  }
}
function choose(color: string) {
  emit('update:modelValue', color)
  remember(color)
}
</script>
<template>
  <div class="min-w-0 space-y-1.5" :data-picker="part">
    <label :for="id" class="block text-sm font-medium">{{ label }}</label>
    <div class="flex min-w-0 items-center gap-2">
      <input
        :id="id"
        :value="modelValue"
        maxlength="7"
        spellcheck="false"
        autocomplete="off"
        :placeholder="placeholder || '#RRGGBB'"
        :data-part="part"
        class="appearance-select min-w-0 flex-1 rounded-lg border border-border-primary bg-card px-3 font-mono"
        @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
        @change="remember(($event.target as HTMLInputElement).value)"
      />
      <input
        type="color"
        :value="validHex(modelValue) ? modelValue : fallback"
        :aria-label="pickerLabel || t('Выбрать цвет') + ' · ' + label"
        class="h-11 w-11 shrink-0 cursor-pointer rounded border border-border-primary bg-card p-1"
        @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
        @change="choose(($event.target as HTMLInputElement).value)"
      />
    </div>
    <details @toggle="readRecent">
      <summary
        class="inline-flex min-h-11 cursor-pointer items-center text-sm text-text-secondary underline underline-offset-2"
      >
        {{ t('Образцы цветов') }}
      </summary>
      <div v-for="(colors, group) in [common, recent]" :key="group">
        <template v-if="colors.length">
          <p class="text-xs text-text-secondary">{{ t(group ? 'Недавние цвета' : 'Палитра') }}</p>
          <div class="flex flex-wrap">
            <button
              v-for="hex in colors"
              :key="hex"
              type="button"
              class="grid h-11 w-11 place-items-center rounded-md focus-visible:outline-focus"
              :title="hex"
              :aria-label="label + ' · ' + hex"
              @click="choose(hex)"
            >
              <span
                aria-hidden="true"
                class="block h-5 w-5 rounded-full border border-border-primary"
                :style="{ backgroundColor: hex }"
              ></span>
            </button>
          </div>
        </template>
      </div>
    </details>
  </div>
</template>
