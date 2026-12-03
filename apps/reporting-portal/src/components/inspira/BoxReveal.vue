<script lang="ts" setup>
import type { HTMLAttributes } from "vue";
import { useReducedMotion } from "motion-v";
const reduced = useReducedMotion();
import { Motion } from "motion-v";

interface BoxRevealProps {
  color?: string;
  duration?: number;
  class?: HTMLAttributes["class"];
  delay?: number;
}

const props = withDefaults(defineProps<BoxRevealProps>(), {
  color: "var(--color-primary)",
  duration: 0.5,
  delay: 0.25,
});

// Motion variants
const initialMainVariants = { opacity: 0, y: 25 };
const visibleMainVariants = {
  opacity: 1,
  y: 0,
};

const initialSlideVariants = { left: "0%" };
const visibleSlideVariants = {
  left: "100%",
};
</script>

<template>
  <div class="relative overflow-hidden" :class="props.class">
    <slot v-if="reduced"/>
    <Motion v-else
      :initial="initialMainVariants"
      :while-in-view="visibleMainVariants"
      :transition="{
        duration: props.duration,
        delay: props.delay * 2,
      }"
    >
      <slot />
    </Motion>
    <Motion
      v-if="!reduced" class="pointer-events-none box-background absolute inset-0 z-20"
      :initial="initialSlideVariants"
      :while-in-view="visibleSlideVariants"
      :transition="{
        duration: props.duration,
        ease: 'easeIn',
        delay: props.delay,
      }"
    />
  </div>
</template>

<style scoped>
.box-background {
  background: v-bind(color);
}
</style>
