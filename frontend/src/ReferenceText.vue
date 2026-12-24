<script setup lang="ts">
import { linkedParts, type ReferenceLink } from './dndbeyond'

defineProps<{ text: string, links?: ReferenceLink[], section?: string, offset?: number }>()
</script>

<template>
  <template v-for="(part, index) in linkedParts(text, links, section, offset)" :key="index">
    <a v-if="part.href" :href="part.href" target="_blank" rel="noopener noreferrer">{{ part.text }}</a>
    <template v-else>{{ part.text }}</template>
  </template>
</template>

<style scoped>
.milkdown .beyond a {
  color: inherit;
  text-decoration: underline;
  text-decoration-color: #bc8629;
  text-underline-offset: 2px;
}
.milkdown .beyond a:hover { text-decoration-thickness: 2px; }
</style>
