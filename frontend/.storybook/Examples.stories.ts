import type { Meta, StoryObj } from '@storybook/sveltekit';
import Examples from './Examples.svelte';

const meta = { title: 'Панель', id: 'panel', component: Examples } satisfies Meta<typeof Examples>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Tokens: Story = { name: 'Палитра, размеры и иконки', args: { example: 'tokens' } };
export const Inputs: Story = { name: 'Поля и валидация', args: { example: 'inputs' } };
export const Loading: Story = { name: 'Загрузка', args: { example: 'loading' } };
export const Empty: Story = { name: 'Пустой список', args: { example: 'empty' } };
export const ErrorState: Story = { name: 'Предупреждение', args: { example: 'error' } };
export const Toast: Story = { name: 'Уведомление', args: { example: 'toast' } };
export const Dialog: Story = { name: 'Диалог', args: { example: 'modal' } };
export const Confirm: Story = { name: 'Подтверждение', args: { example: 'confirm' } };
export const Logs: Story = { name: 'Журнал', args: { example: 'logs' } };
export const Server: Story = { name: 'Создание сервера', args: { example: 'server' } };
export const User: Story = { name: 'Пользователь сервера', args: { example: 'user' } };
export const Node: Story = { name: 'Добавление узла в хаб', args: { example: 'node' } };
export const Spoke: Story = { name: 'Параметры подключения узла', args: { example: 'spoke' } };
export const Sidebar: Story = { name: 'Боковое меню', args: { example: 'sidebar' } };
export const Table: Story = { name: 'Таблица в карточке', args: { example: 'table' } };
export const Tabs: Story = { name: 'Вкладки', args: { example: 'tabs' } };
