<script setup lang="ts">
import { Motion } from "motion-v";
import { onMounted, ref, useSlots, watchEffect } from "vue";

interface Props {
  duration?: number;
  delay?: number;
  blur?: string;
  yOffset?: number;
  class?: string;
}

const props = withDefaults(defineProps<Props>(), {
  duration: 0.42,
  delay: 0.12,
  blur: "6px",
  yOffset: 8,
});

const container = ref(null);
const childElements = ref([]);
const slots = useSlots();
const reduceMotion = ref(false);

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const children = ref<any>([]);

onMounted(() => {
  reduceMotion.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  // This will reactively capture all content provided in the default slot
  watchEffect(() => {
    children.value = slots.default ? slots.default() : [];
  });
});

function getInitial() {
  if (reduceMotion.value) return { opacity: 1, filter: 'blur(0px)', y: 0 };
  return {
    opacity: 0,
    filter: `blur(${props.blur})`,
    y: props.yOffset,
  };
}

function getAnimate() {
  return {
    opacity: 1,
    filter: `blur(0px)`,
    y: 0,
  };
}
</script>

<template>
  <div
    ref="container"
    :class="props.class"
  >
    <Motion
      v-for="(child, index) in children"
      :key="index"
      ref="childElements"
      as="div"
      :initial="getInitial()"
      :while-in-view="getAnimate()"
      :transition="{
        duration: reduceMotion ? 0 : props.duration,
        ease: 'easeInOut',
        delay: props.delay * Number(index),
      }"
    >
      <component :is="child" />
    </Motion>
  </div>
</template>
