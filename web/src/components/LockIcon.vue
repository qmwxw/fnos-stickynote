<template>
  <svg
    viewBox="0 0 24 24"
    :width="size"
    :height="size"
    fill="none"
    stroke="currentColor"
    :stroke-width="strokeWidth"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <rect
      x="4"
      y="11"
      width="16"
      height="10"
      rx="2"
      ry="2"
    />
    <path d="M8 11V7a4 4 0 0 1 8 0v4" />
  </svg>
</template>

<script setup>
defineProps({
  size: {
    type: [Number, String],
    default: 14
  },
  strokeWidth: {
    type: [Number, String],
    default: 2
  }
})
</script>
